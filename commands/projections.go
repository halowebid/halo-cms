package commands

import (
	"context"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"go.laravel.com/console"
)

type RebuildProjections struct{}

func (*RebuildProjections) Name() string { return "projections:rebuild" }
func (*RebuildProjections) Description() string {
	return "Rebuild delivery projections from saved content revisions"
}
func (*RebuildProjections) Run(ctx context.Context, c *console.Console) error {
	if err := posttypes.RebuildProjections(ctx); err != nil {
		return err
	}
	c.Line("Rebuilt delivery projections.")
	return nil
}
