package domain

import (
	"fmt"
	"slices"
	"time"

	"github.com/gritzapp/gritz/internal/taskvar"
)

// Workspace represents a registered workspace from a runner.
type Workspace struct {
	ID          int64     `json:"id"`
	RunnerID    string    `json:"runner_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	OrgID       int64     `json:"org_id"`
	UpdatedAt   time.Time `json:"updated_at"`
	// Variables are the task variables the workspace declares, as the runner
	// registered them.
	Variables []taskvar.Decl `json:"variables,omitempty"`
	// Features are the features the workspace declares, sorted by name, as the
	// runner registered them.
	Features []FeatureDecl `json:"features,omitempty"`
}

// FeatureDecl is a feature a workspace declares.
type FeatureDecl struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// CheckFeatures fails unless every name is a feature w declares. The error
// lists the declared ones.
func (w *Workspace) CheckFeatures(names []string) error {
	declared := make([]string, len(w.Features))
	for i, d := range w.Features {
		declared[i] = d.Name
	}
	for _, name := range names {
		if !slices.Contains(declared, name) {
			return fmt.Errorf("feature %q: not declared by the workspace (declared: %q)", name, declared)
		}
	}
	return nil
}
