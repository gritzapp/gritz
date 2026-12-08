// Package gritzevents is the event source of gritz's own resources: the link
// and event types of schedules, and the events the server emits about them.
package gritzevents

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
	"github.com/gritzapp/gritz/internal/server/taskservice"
	"github.com/gritzapp/gritz/internal/store"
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
				Key:         "name",
				Label:       "Name",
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

// ScheduleMeta is the Meta of a schedule.fired event.
type ScheduleMeta struct {
	ScheduleID int64 `json:"schedule_id"`
	// FiredAt is the occurrence's last_run_at; zero for a fire now, which
	// leaves the schedule's run state alone.
	FiredAt time.Time `json:"fired_at,omitzero"`
}

// ScheduleEvent builds the schedule.fired event of sched's occurrence at
// firedAt (zero for a fire now): an internal event of its org, on its URL,
// whose triggers are its agent's alone.
func ScheduleEvent(sched *model.Schedule, firedAt time.Time) model.InputEvent {
	description := "Schedule fired"
	if sched.Name != "" {
		description = fmt.Sprintf("Schedule %q fired", sched.Name)
	}
	meta, err := json.Marshal(ScheduleMeta{ScheduleID: sched.ID, FiredAt: firedAt})
	if err != nil {
		panic(fmt.Sprintf("gritzevents: marshal schedule meta: %v", err))
	}
	return model.InputEvent{
		Source:      Source,
		Type:        EventTypeScheduleFired,
		Description: description,
		URL:         ScheduleURL(sched.ID),
		Orgs:        []int64{sched.OrgID},
		Attrs:       model.Attrs{"name": {sched.Name}},
		Internal:    true,
		AgentID:     sched.AgentID,
		Meta:        meta,
	}
}

// OutcomeHook returns the outcome hook of source gritz: it records the task
// an occurrence's trigger created as its schedule's last_task_id, in the
// routing transaction, unless the schedule has fired again since.
func OutcomeHook(st *store.Store) func(context.Context, *taskservice.Tx, eventrouter.RouteOutcome) error {
	return func(ctx context.Context, tx *taskservice.Tx, o eventrouter.RouteOutcome) error {
		// A fired test event composes no Meta.
		if len(o.Input.Meta) == 0 {
			return nil
		}
		var meta ScheduleMeta
		if err := json.Unmarshal(o.Input.Meta, &meta); err != nil {
			return err
		}
		if meta.FiredAt.IsZero() {
			return nil
		}
		// The event's triggers are its agent's alone, so a created task is the
		// schedule's.
		for _, m := range o.Triggers {
			if m.TaskID == 0 {
				continue
			}
			if err := st.SetScheduleLastTask(ctx, tx.SQL(), o.OrgID, meta.ScheduleID, meta.FiredAt, m.TaskID); err != nil {
				return err
			}
			// The agent shows its schedules' last task.
			tx.Notify(model.Notification{
				Type:      "change",
				Resources: []model.NotificationResource{{Action: "updated", Type: "agent", ID: o.Input.AgentID}},
				OrgID:     o.OrgID,
				Time:      time.Now(),
			})
		}
		return nil
	}
}
