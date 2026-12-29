// Package a2ax holds helpers for serving A2A with a2a-go that the SDK doesn't
// provide. It knows nothing of gritz.
package a2ax

import (
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"
)

// Text returns the text of parts, joined with blank lines. It returns
// ErrInvalidParams when there are no parts or one is nil, which is how a JSON
// null part decodes, and ErrUnsupportedContentType for a part that isn't text.
func Text(parts a2a.ContentParts) (string, error) {
	if len(parts) == 0 {
		return "", a2a.NewError(a2a.ErrInvalidParams, "no parts")
	}
	var texts []string
	for _, part := range parts {
		if part == nil {
			return "", a2a.NewError(a2a.ErrInvalidParams, "a part is null")
		}
		text, ok := part.Content.(a2a.Text)
		if !ok {
			return "", a2a.NewError(a2a.ErrUnsupportedContentType, "only text parts are supported")
		}
		texts = append(texts, string(text))
	}
	return strings.Join(texts, "\n\n"), nil
}
