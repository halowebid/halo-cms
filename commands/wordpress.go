package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/halowebid/halo-cms/actions/wpmigrations"
	laravel "go.laravel.com"
	"go.laravel.com/console"
)

type RehearseWordPress struct{}

func (*RehearseWordPress) Name() string { return "wordpress:rehearse" }

func (*RehearseWordPress) Description() string {
	return "Replace the WordPress preview without importing content"
}

func (*RehearseWordPress) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "SITE", Description: "Saved migration site ID", Required: true}}
}

func (*RehearseWordPress) Run(ctx context.Context, c *console.Console) error {
	report, err := wpmigrations.RunDryPreview(ctx, c.Args[0], "console")
	if err != nil {
		return err
	}
	c.Line(fmt.Sprintf("fingerprint=%s total=%d create=%d update=%d skip=%d errors=%d excluded=%d",
		report.Fingerprint, report.TotalRecords, report.CreatedCount, report.UpdatedCount, report.SkippedCount, report.ErrorCount, report.ExcludedCount))
	if report.TotalRecords == report.ExcludedCount || report.ErrorCount > 0 {
		return errors.New("check the mapping and preview report before import")
	}
	return nil
}
