package wpmigrations

import "fmt"

type MediaReference struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
}

type MediaAttachment struct {
	ID      int    `json:"id"`
	Path    string `json:"path"`
	Present *bool  `json:"present"`
}

type MediaManifest struct {
	Attachments []MediaAttachment `json:"attachments"`
}

type MediaAsset struct {
	Attachment MediaAttachment `json:"attachment"`
	Placements []string        `json:"placements"`
}

type MediaFinding struct {
	AttachmentID int    `json:"attachmentId"`
	Placement    string `json:"placement"`
	Reason       string `json:"reason"`
}

type MediaInventory struct {
	Assets   []MediaAsset   `json:"assets"`
	Findings []MediaFinding `json:"findings"`
}

func InventoryMedia(snapshot NormalizedSnapshot, manifest MediaManifest) (MediaInventory, error) {
	inventory := MediaInventory{Assets: []MediaAsset{}, Findings: []MediaFinding{}}
	indices := make(map[int]int, len(manifest.Attachments))
	for _, attachment := range manifest.Attachments {
		if attachment.ID <= 0 {
			return MediaInventory{}, invalid("Media attachment ID must be positive.")
		}
		if _, exists := indices[attachment.ID]; exists {
			return MediaInventory{}, invalid(fmt.Sprintf("Duplicate media attachment ID %d.", attachment.ID))
		}
		indices[attachment.ID] = len(inventory.Assets)
		inventory.Assets = append(inventory.Assets, MediaAsset{Attachment: attachment, Placements: []string{}})
	}
	for _, reference := range snapshot.MediaReferences {
		if reference.ID <= 0 || reference.Path == "" {
			return MediaInventory{}, invalid("Media references need a positive attachment ID and placement path.")
		}
		index, exists := indices[reference.ID]
		if !exists {
			index = len(inventory.Assets)
			indices[reference.ID] = index
			inventory.Assets = append(inventory.Assets, MediaAsset{Attachment: MediaAttachment{ID: reference.ID}, Placements: []string{}})
		}
		asset := &inventory.Assets[index]
		asset.Placements = append(asset.Placements, reference.Path)
		reason := ""
		if asset.Attachment.Present == nil {
			reason = "unknown"
		} else if !*asset.Attachment.Present {
			reason = "missing"
		}
		if reason != "" {
			inventory.Findings = append(inventory.Findings, MediaFinding{AttachmentID: reference.ID, Placement: reference.Path, Reason: reason})
		}
	}
	return inventory, nil
}
