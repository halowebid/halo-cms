package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/storage"
)

func VerifyBackupFile(ctx context.Context, expected models.BackupMedia) (bool, bool, error) {
	asset, err := GetAsset(ctx, expected.ID)
	if errors.Is(err, models.ErrNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	file, err := storage.From(ctx).ReadStream(ctx, asset.StoragePath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	defer file.Close()

	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(file, expected.SizeBytes))
	if err != nil {
		return false, false, err
	}
	if size != expected.SizeBytes {
		return true, false, nil
	}
	var extra [1]byte
	_, err = io.ReadFull(file, extra[:])
	if err != nil && !errors.Is(err, io.EOF) {
		return false, false, err
	}
	return true, errors.Is(err, io.EOF) && hex.EncodeToString(hash.Sum(nil)) == expected.SHA256, nil
}
