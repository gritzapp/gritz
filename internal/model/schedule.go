package model

import (
	"fmt"
	"strconv"
	"time"

	"github.com/robfig/cron/v3"
)

// cronParser is the fixed 5-field parser (minute hour day-of-month month
// day-of-week) plus the @daily/@hourly/... descriptors. Pinning the accepted
// fields keeps the grammar explicit and stable: no seconds field, matching what
// users expect from crontab and GitHub Actions. See
// docs/src/content/docs/proposals/implemented/scheduled-tasks.md §"Schedule
// specification".
var cronParser = cron.NewParser(
	cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor,
)

// LinkTypeSchedule is the link type of a schedule.
const LinkTypeSchedule = "gritz.schedule"

// SchedulePrefix prefixes the canonical URL of a schedule.
const SchedulePrefix = "gritz://schedule/"

// ScheduleURL returns the canonical URL of schedule id. Schedule IDs are
// global, so it names no org.
func ScheduleURL(id int64) string {
	return SchedulePrefix + strconv.FormatInt(id, 10)
}

// Schedule names an agent and a cron spec. A server-side scheduler worker
// routes a schedule.fired event on each occurrence; the agent's triggers on it
// create the tasks (see
// docs/src/content/docs/proposals/implemented/schedule-events.md).
type Schedule struct {
	ID    int64  `json:"id"`
	OrgID int64  `json:"org_id"`
	Name  string `json:"name"`

	// AgentID is the agent whose triggers turn the schedule's events into
	// tasks.
	AgentID int64 `json:"agent_id"`

	// Schedule spec.
	CronExpr string `json:"cron_expr"`
	Timezone string `json:"timezone"`
	Enabled  bool   `json:"enabled"`

	// Scheduler bookkeeping.
	NextRunAt  *time.Time `json:"next_run_at,omitempty"` // UTC; nil when disabled/paused
	LastRunAt  *time.Time `json:"last_run_at,omitempty"` // UTC
	LastTaskID *int64     `json:"last_task_id,omitempty"`

	// Ref names the schedule in a CreateAgent or UpdateAgent request, for
	// Autolink reference URLs. Input only: never stored or returned.
	Ref string `json:"-"`
}

// Next returns the first occurrence strictly after `after`, evaluated in the
// schedule's timezone, as UTC. The location is only used to interpret the cron
// fields; the returned instant is absolute. Evaluating in the location on every
// call (never by adding a fixed 24h) keeps local-time semantics correct across
// DST transitions. Returns the zero value and a user-facing error if the cron
// expression or timezone is invalid, or if the expression names a date that
// never occurs (such as 30 February).
func (s *Schedule) Next(after time.Time) (time.Time, error) {
	sched, err := cronParser.Parse(s.CronExpr)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid cron expression %q: %w", s.CronExpr, err)
	}
	loc, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid timezone %q: %w", s.Timezone, err)
	}
	// robfig/cron returns the zero time when nothing matches within five years.
	next := sched.Next(after.In(loc))
	if next.IsZero() {
		return time.Time{}, fmt.Errorf("cron expression %q never occurs", s.CronExpr)
	}
	return next.UTC(), nil
}

// Validate checks that the schedule has a next occurrence, returning Next's
// user-facing error otherwise. Callers surface the error as
// connect.CodeInvalidArgument so an invalid schedule can never be stored.
func (s *Schedule) Validate() error {
	_, err := s.Next(time.Now())
	return err
}

// Reschedule carries prev's run state onto s, which replaces prev in its
// agent; prev is nil for a new schedule. The last run is always prev's.
// NextRunAt stays prev's while the cron expression, timezone and enabled flag
// are unchanged, so saving an agent never drops a due occurrence; otherwise it
// realigns to the next occurrence after now, or nil when s is disabled.
func (s *Schedule) Reschedule(prev *Schedule, now time.Time) error {
	s.NextRunAt, s.LastRunAt, s.LastTaskID = nil, nil, nil
	if prev != nil {
		if prev.ID != s.ID {
			panic(fmt.Sprintf("model: schedule %d rescheduled from schedule %d", s.ID, prev.ID))
		}
		s.LastRunAt, s.LastTaskID = prev.LastRunAt, prev.LastTaskID
		if s.CronExpr == prev.CronExpr && s.Timezone == prev.Timezone && s.Enabled == prev.Enabled {
			s.NextRunAt = prev.NextRunAt
			return nil
		}
	}
	if !s.Enabled {
		return nil
	}
	next, err := s.Next(now)
	if err != nil {
		return err
	}
	s.NextRunAt = &next
	return nil
}
