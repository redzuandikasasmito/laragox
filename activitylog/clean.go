package activitylog

import (
	"context"
	"flag"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"
)

// Clean deletes old activities: activitylog:clean --days 365.
type Clean struct{ days int }

func (*Clean) Name() string        { return "activitylog:clean" }
func (*Clean) Description() string { return "Delete activity log records older than --days" }

func (c *Clean) Flags(flags *flag.FlagSet) {
	flags.IntVar(&c.days, "days", 365, "Delete records older than this many `days`")
}

func (c *Clean) Run(ctx context.Context, out *console.Console) error {
	cutoff := date.Now(ctx).AddDate(0, 0, -c.days)
	n, err := model.Query[Activity]().WhereLt("created_at", cutoff).Delete(ctx)
	if err != nil {
		return err
	}
	out.Successf("Deleted %d activity records.", n)

	return nil
}
