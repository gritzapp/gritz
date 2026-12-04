package protoconv_test

import (
	"testing"

	"github.com/gritzapp/gritz/internal/domain"
	"github.com/gritzapp/gritz/internal/protoconv"
	"gotest.tools/v3/assert"
)

func TestLifecyclePayload_ProtoRoundTrip(t *testing.T) {
	t.Parallel()
	want := &domain.LifecyclePayload{
		Kind:       domain.LifecycleKindSandboxFailed,
		Actor:      domain.RunnerActor,
		FromStatus: "Running",
		ToStatus:   "Failed",
		Message:    "container failed",
	}
	ev := &domain.Event{TaskID: 7, OrgID: 3, Payload: want}

	// domain -> proto -> domain preserves the arm and its fields.
	got := protoconv.EventFromProto(protoconv.EventToProto(ev))
	payload, ok := got.Payload.(*domain.LifecyclePayload)
	assert.Assert(t, ok)
	assert.DeepEqual(t, payload, want)
	assert.Equal(t, payload.Type(), domain.EventTypeLifecycle)
}
