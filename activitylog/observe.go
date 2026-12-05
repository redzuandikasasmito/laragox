package activitylog

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/model"
)

// alwaysHidden columns never appear in recorded changes.
var alwaysHidden = []string{"password", "remember_token"}

// Observe records every create, update, and delete of model T, with the
// signed-in user as the causer. Add the listeners to the application's
// Listeners option:
//
//	Listeners: append(listeners.All, activitylog.Observe[models.Product]()...),
//
// Columns named in hidden (plus password and remember_token) are left out of
// the recorded values. Fields tagged json:"-" are left out of creates and
// deletes. Writes that skip model events, such as raw SQL or bulk updates,
// are not recorded.
//
// The activity is written with the change, in the same transaction.
func Observe[T any](hidden ...string) []laravel.Listener {
	subject := strings.ToLower(reflect.TypeFor[T]().Name())
	skip := append(slices.Clone(alwaysHidden), hidden...)

	return []laravel.Listener{
		laravel.ListenAtDispatch(func(ctx context.Context, e model.Created[T]) error {
			return record(ctx, "created", subject, e.Model, attributes(e.Model, skip))
		}),
		laravel.ListenAtDispatch(func(ctx context.Context, e model.Updated[T]) error {
			changes := map[string]any{}
			for _, c := range e.Changes {
				if !slices.Contains(skip, c.Column) {
					changes[c.Column] = map[string]any{"old": c.Old, "new": c.New}
				}
			}
			if len(changes) == 0 {
				return nil
			}

			return record(ctx, "updated", subject, e.Model, changes)
		}),
		laravel.ListenAtDispatch(func(ctx context.Context, e model.Deleted[T]) error {
			return record(ctx, "deleted", subject, e.Model, attributes(e.Model, skip))
		}),
	}
}

func record(ctx context.Context, event, subject string, m any, props map[string]any) error {
	entry := Log(ctx, strings.ToUpper(event[:1])+event[1:]+" "+subject).Event(event)
	if id := reflect.Indirect(reflect.ValueOf(m)).FieldByName("ID"); id.IsValid() {
		entry.On(subject, id.Interface())
	}
	for k, v := range props {
		entry.With(k, v)
	}

	return entry.Save()
}

// attributes returns the model's JSON fields, minus the hidden ones.
func attributes(m any, skip []string) map[string]any {
	b, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	var out map[string]any
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	for _, k := range skip {
		delete(out, k)
	}

	return out
}
