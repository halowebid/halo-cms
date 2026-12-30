package commands

import (
	"context"

	"github.com/halowebid/halo-cms/actions/delivery"
	"go.laravel.com/console"
)

type GenerateOpenAPI struct{}

func (*GenerateOpenAPI) Name() string { return "openapi:generate" }

func (*GenerateOpenAPI) Description() string {
	return "Print a deterministic OpenAPI 3.1 JSON specification for the Content Delivery API"
}

func (*GenerateOpenAPI) Run(ctx context.Context, c *console.Console) error {
	raw, err := delivery.GenerateOpenAPI(ctx, false)
	if err != nil {
		return err
	}
	c.Line(string(raw))
	return nil
}
