package pagerdutyserver

import "github.com/gritzapp/gritz/internal/model"

// EnqueuedInputs returns the events of every Enqueue call, in call order.
func (mock *EventsMock) EnqueuedInputs() []model.InputEvent {
	var inputs []model.InputEvent
	for _, call := range mock.EnqueueCalls() {
		inputs = append(inputs, call.Events...)
	}
	return inputs
}
