package models

type MediaFolder struct {
	ID       string `db:"id" json:"id"`
	Name     string `db:"name" json:"name"`
	ParentID string `db:"parent_id" json:"parentId"`
}

type MediaAsset struct {
	ID             string `db:"id" json:"id"`
	FolderID       string `db:"folder_id" json:"folderId"`
	Name           string `db:"name" json:"name"`
	Filename       string `db:"filename" json:"filename"`
	StoragePath    string `db:"storage_path" json:"-"`
	MimeType       string `db:"mime_type" json:"mimeType"`
	SizeBytes      int64  `db:"size_bytes" json:"sizeBytes"`
	SHA256         string `db:"sha256" json:"sha256"`
	Width          int    `db:"width" json:"width"`
	Height         int    `db:"height" json:"height"`
	AltText        string `db:"alt_text" json:"altText"`
	Caption        string `db:"caption" json:"caption"`
	Creator        string `db:"creator" json:"creator"`
	URL            string `db:"-" json:"url"`
	IsImage        bool   `db:"-" json:"isImage"`
	ReferenceCount int    `db:"-" json:"referenceCount"`
}
