package protoconv_test

import (
	"testing"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/protoconv"
	"gotest.tools/v3/assert"
)

func TestLifecyclePayload_ProtoRoundTrip(t *testing.T) {
	t.Parallel()
	want := &model.LifecyclePayload{
		Kind:       model.LifecycleKindSandboxFailed,
		Actor:      model.RunnerActor,
		FromStatus: "Running",
		ToStatus:   "Failed",
		Message:    "container failed",
	}
	ev := &model.Event{TaskID: 7, OrgID: 3, Payload: want}

	// model -> proto -> model preserves the arm and its fields.
	got := protoconv.EventFromProto(protoconv.EventToProto(ev))
	payload, ok := got.Payload.(*model.LifecyclePayload)
	assert.Assert(t, ok)
	assert.DeepEqual(t, payload, want)
	assert.Equal(t, payload.Type(), model.EventTypeLifecycle)
}
