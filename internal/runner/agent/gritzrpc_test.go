package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/gritzapp/gritz/internal/runner/agent/gritzrpc"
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
	var params gritzrpc.StartParams
	if err := json.Unmarshal(start.Params, &params); err != nil {
		fail("decode run/start params: %v", err)
	}
	data, err := json.Marshal(params)
	if err != nil {
		fail("encode run/start params: %v", err)
	}
	if err := os.WriteFile(os.Getenv("GRITZRPC_TEST_OUT"), data, 0o644); err != nil {
		fail("write params: %v", err)
	}
	logParams, err := json.Marshal(gritzrpc.LogParams{
		Level: "warn",
		Msg:   "step finished",
		Attrs: map[string]any{"step": "plan", "ms": 1532},
	})
	if err != nil {
		fail("encode log params: %v", err)
	}
	_ = enc.Encode(gritzrpc.Message{JSONRPC: "2.0", Method: gritzrpc.MethodLog, Params: logParams})
	id := int64(7)
	_ = enc.Encode(gritzrpc.Message{JSONRPC: "2.0", ID: &id, Method: "tools/list"})
	var reply gritzrpc.Message
	if err := dec.Decode(&reply); err != nil || reply.Error == nil || reply.Error.Code != gritzrpc.CodeMethodNotFound {
		fail("read reply: %v %+v", err, reply)
	}
	_ = enc.Encode(gritzrpc.Message{JSONRPC: "2.0", ID: start.ID, Result: json.RawMessage(`{}`)})
}
