package commands

import (
	"context"

	"github.com/halowebid/halo-cms/actions/forms"
	laravel "go.laravel.com"
	"go.laravel.com/console"
)

type NotifyContact struct{}

func (*NotifyContact) Name() string { return "contact:notify" }

func (*NotifyContact) Description() string { return "Send up to 25 private inbox alerts" }

func (*NotifyContact) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "STATUS", Description: "pending or failed", Required: true}}
}

func (*NotifyContact) Run(ctx context.Context, c *console.Console) error {
	return forms.Notify(ctx, c.Args[0])
}
