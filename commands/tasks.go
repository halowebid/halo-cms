package commands

import (
	"context"
	"fmt"

	taskactions "github.com/halowebid/halo-cms/actions/tasks"
	"go.laravel.com/console"
)

type RunScheduledTasks struct{}

func (*RunScheduledTasks) Name() string        { return "tasks:run" }
func (*RunScheduledTasks) Description() string { return "Execute due operational scheduled tasks" }

func (*RunScheduledTasks) Run(ctx context.Context, c *console.Console) error {
	count, err := taskactions.RunDue(ctx)
	if err != nil {
		return err
	}
	c.Info(fmt.Sprintf("Executed %d due scheduled task(s).", count))
	return nil
}
