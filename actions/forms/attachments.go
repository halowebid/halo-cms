package forms

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image/png"

	"go.laravel.com/db"
)

const maxImageBytes = 128 << 10

// Store only decoded pixels. Keep the source digest to distinguish changed retries.
func privateImage(encoded string) (string, string, error) {
	if encoded == "" {
		return "", "", nil
	}
	if len(encoded) > base64.StdEncoding.EncodedLen(maxImageBytes) {
		return "", "", ErrInvalidAnswers
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(raw) > maxImageBytes {
		return "", "", ErrInvalidAnswers
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width > 2048 || cfg.Height > 2048 {
		return "", "", ErrInvalidAnswers
	}
	source := bytes.NewReader(raw)
	img, err := png.Decode(source)
	if err != nil || source.Len() != 0 {
		return "", "", ErrInvalidAnswers
	}
	var clean bytes.Buffer
	if err := png.Encode(&clean, img); err != nil || clean.Len() > maxImageBytes {
		return "", "", ErrInvalidAnswers
	}
	return base64.StdEncoding.EncodeToString(clean.Bytes()), fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

func Attachment(ctx context.Context, id string) ([]byte, error) {
	type file struct {
		Attachment string `db:"attachment"`
	}
	row, err := db.Table("contact_inquiries").Select("attachment").WhereEq("id", id).WhereNe("attachment_hash", "").First[file](ctx)
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(row.Attachment)
}
