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
	return verifyFile(ctx, asset.StoragePath, expected.SizeBytes, expected.SHA256)
}

func verifyFile(ctx context.Context, path string, sizeBytes int64, sha string) (bool, bool, error) {
	file, err := storage.From(ctx).ReadStream(ctx, path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	defer file.Close()

	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(file, sizeBytes))
	if err != nil {
		return false, false, err
	}
	if size != sizeBytes {
		return true, false, nil
	}
	var extra [1]byte
	_, err = io.ReadFull(file, extra[:])
	if err != nil && !errors.Is(err, io.EOF) {
		return false, false, err
	}
	return true, errors.Is(err, io.EOF) && hex.EncodeToString(hash.Sum(nil)) == sha, nil
}
