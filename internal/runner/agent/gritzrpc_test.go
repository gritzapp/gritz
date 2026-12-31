package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc"
	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc/gritzrpcv1"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/assert/cmp"
)

// TestMain runs the test binary as a gritzrpc test agent when
// GRITZRPC_TEST_AGENT is set, and runs the tests otherwise.
func TestMain(m *testing.M) {
	if scenario := os.Getenv("GRITZRPC_TEST_AGENT"); scenario != "" {
		runTestAgent(scenario)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runTestAgent speaks gritzrpc on stdio, as the named scenario:
//
//   - ok: writes the run/start params to GRITZRPC_TEST_OUT, sends a log line,
//     sends a request and checks it is answered with method not found, then
//     responds {}.
func runTestAgent(scenario string) {
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	fail := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "test agent: "+format+"\n", args...)
		os.Exit(1)
	}
	if scenario != "ok" {
		fail("unknown scenario %q", scenario)
	}
	var start gritzrpc.Message
	if err := dec.Decode(&start); err != nil || start.Method != gritzrpc.MethodRunStart {
		fail("read run/start: %v %+v", err, start)
	}
	if err := os.WriteFile(os.Getenv("GRITZRPC_TEST_OUT"), start.Params, 0o644); err != nil {
		fail("write params: %v", err)
	}
	logParams, err := json.Marshal(gritzrpcv1.LogParams{
		Level: "warn",
		Msg:   "step finished",
		Attrs: map[string]any{"step": "plan", "ms": 1532},
	})
	if err != nil {
		fail("encode log params: %v", err)
	}
	_ = enc.Encode(gritzrpc.Message{JSONRPC: "2.0", Method: gritzrpcv1.MethodLog, Params: logParams})
	id := int64(7)
	_ = enc.Encode(gritzrpc.Message{JSONRPC: "2.0", ID: &id, Method: "tools/list"})
	var reply gritzrpc.Message
	if err := dec.Decode(&reply); err != nil || reply.Error == nil || reply.Error.Code != gritzrpc.CodeMethodNotFound {
		fail("read reply: %v %+v", err, reply)
	}
	_ = enc.Encode(gritzrpc.Message{JSONRPC: "2.0", ID: start.ID, Result: json.RawMessage(`{}`)})
}

func TestGritzRPCAgent_ProtocolV1(t *testing.T) {
	t.Parallel()
	// Arrange - the test binary as the ok gritzrpc agent, on protocol 1
	exe, err := os.Executable()
	assert.NilError(t, err)
	out := filepath.Join(t.TempDir(), "start.json")
	logPath := filepath.Join(t.TempDir(), "log")
	log := OpenDriverLog(logPath, nil)
	a := &GritzRPCAgent{
		log:     log,
		cwd:     t.TempDir(),
		env:     []string{"GRITZRPC_TEST_AGENT=ok", "GRITZRPC_TEST_OUT=" + out},
		options: &GritzRPCOptions{Command: exe, Protocol: 1},
	}

	// Act
	err = a.Prompt(t.Context(), Turn{Task: &gritzv1.Task{Id: 1}})

	// Assert - the agent received v1 params, and its log line reached the driver log
	assert.NilError(t, err)
	assert.NilError(t, log.Close())
	data, err := os.ReadFile(out)
	assert.NilError(t, err)
	var got gritzrpcv1.StartParams
	assert.NilError(t, json.Unmarshal(data, &got))
	assert.Equal(t, got.ProtocolVersion, 1)
	logData, err := os.ReadFile(logPath)
	assert.NilError(t, err)
	assert.Assert(t, cmp.Contains(string(logData), `level=WARN msg="step finished" agent=gritzrpc ms=1532 step=plan`))
}
