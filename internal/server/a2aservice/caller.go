package a2aservice

import (
	"fmt"
	"strconv"

	"github.com/gritzapp/gritz/internal/model"
)

// statusEvent is the event that tells t's caller that t ended without a
// report from its agent: the server failed it, or someone other than the
// caller canceled it. Its description says what happened, its data is the
// server's reason, and its details name the side that had the work.
func statusEvent(t *model.A2ATask) *model.ExternalPayload {
	worker := t.Worker()
	var description string
	switch t.State {
	case model.A2ATaskStateFailed:
		description = fmt.Sprintf("The A2A task you sent %s failed", worker.Label())
	case model.A2ATaskStateCanceled:
		description = fmt.Sprintf("The A2A task you sent %s was canceled by someone else", worker.Label())
	default:
		panic("a2aservice: a status event of a " + string(t.State) + " a2atask")
	}
	details := t.CallerReportDetails()
	details["agent_id"] = strconv.FormatInt(t.AgentID, 10)
	details["task_id"] = strconv.FormatInt(t.TaskID, 10)
	return &model.ExternalPayload{
		Source:      Source,
		EventType:   EventTypeStatus,
		Description: description,
		Data:        t.StatusMessage,
		Details:     details,
	}
}
