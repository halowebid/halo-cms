package accounts

import (
	"context"

	"github.com/halowebid/halo-cms/actions/posttypes"
)

type roleType struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	Singleton bool   `json:"singleton"`
}

func ListRoleTypes(ctx context.Context) ([]roleType, error) {
	types, err := posttypes.ListActive(ctx)
	if err != nil {
		return nil, err
	}
	options := make([]roleType, 0, len(types))
	for _, postType := range types {
		options = append(options, roleType{Key: postType.Key, Label: postType.Label, Singleton: postType.Kind == "singleton"})
	}
	return options, nil
}
