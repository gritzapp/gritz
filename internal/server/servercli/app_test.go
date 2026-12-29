package servercli

import (
	"fmt"
	"testing"
	"time"

	"github.com/gritzapp/gritz/internal/server/archiver"
	"github.com/gritzapp/gritz/internal/server/atlassianserver"
	"github.com/gritzapp/gritz/internal/server/githubserver"
	"github.com/gritzapp/gritz/internal/server/scheduler"
	"go.uber.org/fx"
)

// TestAppGraph checks gritz server's graph for every combination of its
// optional modules: missing providers, cycles and missing inputs fail here
// rather than at startup. It calls no constructor, so it needs no database.
func TestAppGraph(t *testing.T) {
	for combo := range 1 << 5 {
		cfg := &Config{}
		if combo&1 != 0 {
			cfg.GitHub = &githubserver.Config{}
		}
		if combo&2 != 0 {
			cfg.Atlassian = &atlassianserver.Config{}
		}
		if combo&4 != 0 {
			cfg.NoAuth = true
		}
		if combo&8 != 0 {
			cfg.Archiver = &archiver.Config{Interval: time.Minute}
		}
		if combo&16 != 0 {
			cfg.Scheduler = &scheduler.Config{Interval: time.Minute}
		}
		t.Run(fmt.Sprintf("%05b", combo), func(t *testing.T) {
			if err := fx.ValidateApp(App(t.Context(), cfg), fx.NopLogger); err != nil {
				t.Fatal(err)
			}
		})
	}
}
