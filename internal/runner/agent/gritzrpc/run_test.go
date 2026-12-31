package gritzrpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"testing"
	"time"

	"gotest.tools/v3/assert"
)

// TestMain runs the test binary as a gritzrpc test agent when
// GRITZRPC_TEST_AGENT names a scenario, and runs the tests otherwise.
func TestMain(m *testing.M) {
	if scenario := os.Getenv("GRITZRPC_TEST_AGENT"); scenario != "" {
		runTestAgent(scenario)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runTestAgent speaks gritzrpc on stdio, as the named scenario:
//
//   - error: responds with error -32001 "boom".
//   - exit: exits 3 without responding.
//   - noise: prints a non-JSON stdout line, then blocks.
//   - cancel-ok: blocks until run/cancel, logs, then responds {}.
//   - cancel-ignore: ignores run/cancel and blocks until killed.
func runTestAgent(scenario string) {
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	fail := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "test agent: "+format+"\n", args...)
		os.Exit(1)
	}
	var start Message
	if err := dec.Decode(&start); err != nil || start.Method != MethodRunStart {
		fail("read run/start: %v %+v", err, start)
	}

	switch scenario {
	case "error":
		_ = enc.Encode(Message{JSONRPC: "2.0", ID: start.ID, Error: &Error{Code: -32001, Message: "boom"}})
	case "exit":
		os.Exit(3)
	case "noise":
		fmt.Println("this is not json-rpc")
		time.Sleep(time.Hour)
	case "cancel-ok":
		var cancel Message
		if err := dec.Decode(&cancel); err != nil || cancel.Method != MethodRunCancel {
			fail("read run/cancel: %v %+v", err, cancel)
		}
		_ = enc.Encode(Message{JSONRPC: "2.0", Method: MethodLog, Params: json.RawMessage(`{"msg":"cancelled gracefully"}`)})
		_ = enc.Encode(Message{JSONRPC: "2.0", ID: start.ID, Result: json.RawMessage(`{}`)})
	case "cancel-ignore":
		time.Sleep(time.Hour)
	default:
		fail("unknown scenario %q", scenario)
	}
}

// testOptions returns options running the test binary as the given scenario.
func testOptions(t *testing.T, scenario string) Options {
	t.Helper()
	exe, err := os.Executable()
	assert.NilError(t, err)
	var stderr bytes.Buffer
	return Options{
		Command: exe,
		Dir:     t.TempDir(),
		Env:     []string{"GRITZRPC_TEST_AGENT=" + scenario},
		Params:  json.RawMessage(`{}`),
		Log:     slog.New(slog.DiscardHandler),
		Stderr:  &stderr,
	}
}

func TestRun_Error(t *testing.T) {
	t.Parallel()
	// Arrange
	opts := testOptions(t, "error")

	// Act
	err := Run(t.Context(), opts)

	// Assert
	assert.Error(t, err, "gritzrpc agent: boom (code -32001)")
}

func TestRun_Exit(t *testing.T) {
	t.Parallel()
	// Arrange
	opts := testOptions(t, "exit")

	// Act
	err := Run(t.Context(), opts)

	// Assert
	assert.Error(t, err, "gritzrpc agent exited without responding: exit status 3")
}

func TestRun_Noise(t *testing.T) {
	t.Parallel()
	// Arrange - the agent ignores run/cancel, so the stop needs SIGTERM
	opts := testOptions(t, "noise")
	opts.cancelGrace = 100 * time.Millisecond

	// Act - returns only once the agent is stopped
	err := Run(t.Context(), opts)

	// Assert
	assert.Error(t, err, "gritzrpc agent: invalid stdout line: this is not json-rpc")
}

func TestRun_CancelOK(t *testing.T) {
	t.Parallel()
	// Arrange - the default grace, so the agent answers run/cancel itself
	opts := testOptions(t, "cancel-ok")
	var notes []string
	opts.Notify = func(_ context.Context, method string, params json.RawMessage) bool {
		notes = append(notes, method+" "+string(params))
		return true
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Act
	err := Run(ctx, opts)

	// Assert - cancelled despite the agent's successful response
	assert.Assert(t, errors.Is(err, context.Canceled), "err: %v", err)
	assert.DeepEqual(t, notes, []string{`log {"msg":"cancelled gracefully"}`})
}

func TestRun_CancelIgnore(t *testing.T) {
	t.Parallel()
	// Arrange
	opts := testOptions(t, "cancel-ignore")
	opts.cancelGrace = 100 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Act - returns only once SIGTERM has stopped the agent
	err := Run(ctx, opts)

	// Assert
	assert.Assert(t, errors.Is(err, context.Canceled), "err: %v", err)
}
