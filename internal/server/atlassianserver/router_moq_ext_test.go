package atlassianserver

import "github.com/gritzapp/gritz/internal/model"

// RoutedInputs returns the input event of every Route call, in call order.
func (mock *RouterMock) RoutedInputs() []model.InputEvent {
	var inputs []model.InputEvent
	for _, call := range mock.RouteCalls() {
		inputs = append(inputs, call.Input)
	}
	return inputs
}
