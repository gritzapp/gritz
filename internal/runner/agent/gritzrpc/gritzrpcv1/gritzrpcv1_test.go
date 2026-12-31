package gritzrpcv1

import (
	"os/exec"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

// gritzrpcv1 is read by agent authors and must not pull the protos onto the
// wire, so it imports only the standard library.
func TestImportsOnlyStandardLibrary(t *testing.T) {
	t.Parallel()
	// Arrange
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", ".")

	// Act
	out, err := cmd.Output()

	// Assert
	assert.NilError(t, err)
	assert.DeepEqual(t, strings.Fields(string(out)), []string{"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv1"})
}
