// Package migrations holds the activity log table.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All lists the package's migrations.
var All = []db.Migration{
	{Name: "2026_12_01_000000_create_activities_table", Run: createActivitiesTable},
}

func createActivitiesTable(ctx context.Context) error {
	return schema.Create(ctx, "activities", func(table *schema.Blueprint) {
		table.ID()
		table.String("log_name").Index()
		table.String("event").Nullable()
		table.Text("description")
		table.String("subject_type").Nullable()
		table.String("subject_id").Nullable()
		table.String("causer_id").Nullable().Index()
		table.JSON("properties").Nullable()
		table.String("request_id").Nullable()
		table.String("ip").Nullable()
		table.Timestamp("created_at").Index()
		table.Index("subject_type", "subject_id")
	})
}
