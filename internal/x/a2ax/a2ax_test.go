package a2ax

import (
	"testing"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"gotest.tools/v3/assert"
)

func TestText(t *testing.T) {
	// Act
	got, err := Text(a2a.ContentParts{a2a.NewTextPart("Fix the bug."), a2a.NewTextPart("It is in main.go.")})

	// Assert
	assert.NilError(t, err)
	assert.Equal(t, got, "Fix the bug.\n\nIt is in main.go.")
}

func TestText_Invalid(t *testing.T) {
	tests := []struct {
		name  string
		parts a2a.ContentParts
		err   error
		msg   string
	}{
		{"no parts", nil, a2a.ErrInvalidParams, "no parts"},
		{"null part", a2a.ContentParts{a2a.NewTextPart("hi"), nil}, a2a.ErrInvalidParams, "a part is null"},
		{"URL part", a2a.ContentParts{a2a.NewTextPart("see"), a2a.NewFileURLPart("https://example.com/a.png", "image/png")}, a2a.ErrUnsupportedContentType, "only text parts are supported"},
		{"data part", a2a.ContentParts{a2a.NewDataPart(map[string]any{"k": "v"})}, a2a.ErrUnsupportedContentType, "only text parts are supported"},
		{"raw part", a2a.ContentParts{a2a.NewRawPart([]byte("x"))}, a2a.ErrUnsupportedContentType, "only text parts are supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := Text(tt.parts)

			// Assert
			assert.ErrorIs(t, err, tt.err)
			assert.Error(t, err, tt.msg)
		})
	}
}
