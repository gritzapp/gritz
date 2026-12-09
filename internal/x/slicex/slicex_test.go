package slicex

import (
	"testing"

	"gotest.tools/v3/assert"
)

func TestAt(t *testing.T) {
	t.Parallel()
	s := []string{"a", "b", "c"}
	tests := []struct {
		name string
		i    int
		want string
	}{
		{name: "first", i: 0, want: "a"},
		{name: "middle", i: 1, want: "b"},
		{name: "last", i: -1, want: "c"},
		{name: "first from end", i: -3, want: "a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, At(s, tt.i), tt.want)
		})
	}
}
