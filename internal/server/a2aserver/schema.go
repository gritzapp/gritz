package a2aserver

import (
	"regexp"
	"strings"

	"github.com/gritzapp/gritz/internal/model"
	"github.com/gritzapp/gritz/internal/server/eventrouter"
)

// contextPrefix prefixes a context ID in the context's URN.
const contextPrefix = "urn:gritz:a2a:context:"

// contextIDPattern is the form of a context ID, generated or client-supplied.
var contextIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// init registers a2aserver's schemas on the process-wide default registry.
func init() {
	RegisterSchemas(eventrouter.DefaultSchemaRegistry)
}

// canonicalContext returns raw when it is a context's URN, which is its own
// canonical form.
func canonicalContext(raw string) (string, bool) {
	id, ok := strings.CutPrefix(raw, contextPrefix)
	if !ok || !contextIDPattern.MatchString(id) {
		return "", false
	}
	return raw, true
}

// RegisterSchemas records the a2a.context link type and the a2a:message and
// a2a:cancel event types on reg. Both types are Public: their events carry no
// actor, so only a public trigger or link kind event entry can admit them.
func RegisterSchemas(reg *eventrouter.SchemaRegistry) {
	reg.MustRegisterLinkType(model.LinkTypeDef{
		Name:      LinkTypeContext,
		Source:    Source,
		Label:     "A2A: Context",
		Canonical: canonicalContext,
	})
	reg.MustRegister(model.EventTypeDef{
		Source:    Source,
		Type:      EventTypeMessage,
		Label:     "A2A: Message",
		LinkTypes: []string{LinkTypeContext},
		Public:    true,
		Attrs: []model.AttrDef{
			{
				Key:         "body",
				Label:       "Message",
				Placeholder: "gritz:",
				Help:        "Matched against the text of the client's message.",
			},
			{
				Key:         "url",
				Label:       "Context URN",
				Placeholder: contextPrefix,
				Help:        "Matched against the URN of the message's context, " + contextPrefix + "<contextId>.",
			},
		},
	})
	reg.MustRegister(model.EventTypeDef{
		Source:    Source,
		Type:      EventTypeCancel,
		Label:     "A2A: Cancel",
		LinkTypes: []string{LinkTypeContext},
		Public:    true,
		Attrs: []model.AttrDef{{
			Key:         "url",
			Label:       "Context URN",
			Placeholder: contextPrefix,
			Help:        "Matched against the URN of the cancelled task's context, " + contextPrefix + "<contextId>.",
		}},
	})
}
