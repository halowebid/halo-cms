package wpmigrations

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/models"
)

type MediaReference struct {
	ID   int    `json:"id"`
	Path string `json:"path"`
}

type MediaAttachment struct {
	AssetID string `json:"assetId,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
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

func mediaPlacementMatchesPost(path string, post NormalizedPost) bool {
	return post.Type != "" && post.ID != "" && strings.HasPrefix(path, post.Type+":"+post.ID+".")
}

func mediaDiagnostics(snapshot NormalizedSnapshot, post NormalizedPost) []string {
	inventory, err := InventoryMedia(snapshot, snapshot.MediaManifest)
	if err != nil {
		return []string{err.Error()}
	}
	diagnostics := []string{}
	for _, finding := range inventory.Findings {
		if mediaPlacementMatchesPost(finding.Placement, post) {
			diagnostics = append(diagnostics, fmt.Sprintf("Media attachment %d is %s at %s.", finding.AttachmentID, finding.Reason, finding.Placement))
		}
	}
	return diagnostics
}

func InventoryMedia(snapshot NormalizedSnapshot, manifest MediaManifest) (MediaInventory, error) {
	inventory := MediaInventory{Assets: []MediaAsset{}, Findings: []MediaFinding{}}
	indices := make(map[int]int, len(manifest.Attachments))
	for _, attachment := range manifest.Attachments {
		if attachment.ID <= 0 {
			return MediaInventory{}, invalid("Media attachment ID must be positive.")
		}
		if !isSafeMigrationPath(attachment.Path) {
			return MediaInventory{}, invalid("Unsafe escaping file path in media manifest.")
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

func parseImportSource(ctx context.Context, raw []byte) (NormalizedSnapshot, error) {
	snap, err := ParseSource(raw)
	if err != nil {
		return NormalizedSnapshot{}, err
	}
	if _, err := stagedImages(ctx, snap); err != nil {
		return NormalizedSnapshot{}, err
	}
	return snap, nil
}

func stagedImages(ctx context.Context, snap NormalizedSnapshot) (map[string]string, error) {
	urls := map[string]string{}
	for _, post := range snap.Posts {
		if post.Type == "attachment" && post.AttachmentURL != "" {
			urls[post.ID] = post.AttachmentURL
		}
	}
	images := map[string]string{}
	seen := map[string]bool{}
	var bytes int64
	for _, attachment := range snap.MediaManifest.Attachments {
		if attachment.AssetID == "" && attachment.SHA256 == "" {
			continue
		}
		url := urls[strconv.Itoa(attachment.ID)]
		_, decodeErr := hex.DecodeString(attachment.SHA256)
		if url == "" || len(attachment.AssetID) != 21 || decodeErr != nil || len(attachment.SHA256) != 64 || attachment.Present == nil || !*attachment.Present {
			return nil, invalid(fmt.Sprintf("Check the URL, asset ID, presence, and SHA-256 for attachment %d.", attachment.ID))
		}
		if seen[url] {
			return nil, invalid("Multiple attachments use the same image URL.")
		}
		seen[url] = true
		if len(seen) > 128 {
			return nil, invalid("Review at most 128 staged images per snapshot.")
		}
		asset, err := media.GetAsset(ctx, attachment.AssetID)
		if errors.Is(err, models.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !asset.IsImage || asset.SHA256 != attachment.SHA256 {
			continue
		}
		bytes += asset.SizeBytes
		if bytes > 128<<20 {
			return nil, invalid("Review at most 128 MiB of staged images per snapshot.")
		}
		// Source URLs are lookup keys only. Read bytes only from managed storage.
		if err := media.VerifyForPublication(ctx, asset.ID, attachment.SHA256); err != nil {
			if errors.Is(err, models.ErrInvalid) {
				continue
			}
			return nil, err
		}
		images[url] = asset.ID
	}
	return images, nil
}
