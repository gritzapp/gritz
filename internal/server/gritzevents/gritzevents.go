// Package gritzevents is the event source of gritz's own resources: the link
// and event types of schedules, and the events the server emits about them.
package gritzevents

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
)

// Source is the event source of gritz's own resources.
const Source = "gritz"

// LinkTypeSchedule is the link type of a schedule.
const LinkTypeSchedule = "gritz.schedule"

// EventTypeScheduleFired is the event a schedule emits on each occurrence.
const EventTypeScheduleFired = "schedule.fired"

const schedulePrefix = "gritz://schedule/"

// init registers gritzevents' schemas on the process-wide default registry.
func init() {
	RegisterSchemas(eventrouter.DefaultSchemaRegistry)
}

// ScheduleURL returns the canonical URL of schedule id. Schedule IDs are
// global, so it names no org.
func ScheduleURL(id int64) string {
	return schedulePrefix + strconv.FormatInt(id, 10)
}

// canonicalSchedule returns raw when it is a schedule's canonical URL.
func canonicalSchedule(raw string) (string, bool) {
	rest, ok := strings.CutPrefix(raw, schedulePrefix)
	if !ok {
		return "", false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil || id <= 0 {
		return "", false
	}
	return ScheduleURL(id), true
}

// RegisterSchemas registers the gritz link and event types into r. They are
// not Public: the server emits them as internal events, which every org
// routes as a member's.
func RegisterSchemas(r *eventrouter.SchemaRegistry) {
	r.MustRegisterLinkType(model.LinkTypeDef{
		Name:      LinkTypeSchedule,
		Source:    Source,
		Label:     "gritz: Schedule",
		Canonical: canonicalSchedule,
	})
	r.MustRegister(model.EventTypeDef{
		Source:    Source,
		Type:      EventTypeScheduleFired,
		Label:     "gritz: Schedule Fired",
		LinkTypes: []string{LinkTypeSchedule},
		Attrs: []model.AttrDef{
			{
				Key:         "schedule",
				Label:       "Schedule",
				Placeholder: "nightly",
				Help:        "Name of the schedule that fired, one of the agent's own.",
			},
			{
				Key:         "url",
				Label:       "Schedule URL",
				Placeholder: schedulePrefix,
				Help:        "Matched against the schedule's URL, gritz://schedule/<id>.",
			},
		},
	})
}

// ScheduleEvent builds the schedule.fired event of sched: an internal event
// of its org, on its URL, whose triggers are its agent's alone.
func ScheduleEvent(sched *model.Schedule) model.InputEvent {
	description := "Schedule fired"
	if sched.Name != "" {
		description = fmt.Sprintf("Schedule %q fired", sched.Name)
	}
	return model.InputEvent{
		Source:      Source,
		Type:        EventTypeScheduleFired,
		Description: description,
		URL:         ScheduleURL(sched.ID),
		Orgs:        []int64{sched.OrgID},
		Attrs:       model.Attrs{"schedule": {sched.Name}},
		Internal:    true,
		AgentID:     sched.AgentID,
	}
}
