package gritzevents

import (
	"testing"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"gotest.tools/v3/assert"
)

func TestSchemaRegistration(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)

	// Not public: the server emits it, and every org routes it as a member's.
	def, ok := reg.EventTypeFor(Source, EventTypeScheduleFired)
	assert.Assert(t, ok)
	assert.Equal(t, def.Public, false)
	assert.DeepEqual(t, def.LinkTypes, []string{LinkTypeSchedule})
	var keys []string
	for _, attr := range def.Attrs {
		keys = append(keys, attr.Key)
	}
	assert.DeepEqual(t, keys, []string{"schedule", "url"})
}

func TestScheduleCanonical(t *testing.T) {
	reg := eventrouter.NewSchemaRegistry()
	RegisterSchemas(reg)
	lt, ok := reg.LinkType(LinkTypeSchedule)
	assert.Assert(t, ok)

	got, ok := lt.Canonical(ScheduleURL(42))
	assert.Assert(t, ok)
	assert.Equal(t, got, "gritz://schedule/42")
	for _, raw := range []string{
		"gritz://schedule/",
		"gritz://schedule/0",
		"gritz://schedule/-1",
		"gritz://schedule/42/x",
		"gritz://task/42",
		"https://gritz.dev/schedule/42",
	} {
		_, ok := lt.Canonical(raw)
		assert.Assert(t, !ok, raw)
	}
}

func TestScheduleEvent(t *testing.T) {
	got := ScheduleEvent(&model.Schedule{ID: 7, OrgID: 3, AgentID: 5, Name: "nightly"})

	assert.DeepEqual(t, got, model.InputEvent{
		Source:      "gritz",
		Type:        "schedule.fired",
		Description: `Schedule "nightly" fired`,
		URL:         "gritz://schedule/7",
		Orgs:        []int64{3},
		Attrs:       model.Attrs{"schedule": {"nightly"}},
		Internal:    true,
		AgentID:     5,
		TaskName:    "nightly",
	})
}
