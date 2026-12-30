package commands

import (
	"context"
	"fmt"

	"github.com/halowebid/halo-cms/actions/releases"
	"go.laravel.com/console"
)

type ProcessReleases struct{}

func (*ProcessReleases) Name() string { return "releases:process" }

func (*ProcessReleases) Description() string {
	return "Execute due scheduled editorial releases and close missed ones"
}

func (*ProcessReleases) Run(ctx context.Context, c *console.Console) error {
	count, err := releases.ProcessDue(ctx, nil)
	if err != nil {
		return err
	}
	c.Info(fmt.Sprintf("Processed %d scheduled release(s).", count))
	return nil
}
