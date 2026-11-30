package model

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// AttrDef is a self-describing attribute dimension a trigger may condition on.
// Key is the machine name conditions reference and that agent validation and
// the matcher check against; Label, Help, and Placeholder are display copy the
// trigger editor renders straight from the schema (rather than hardcoding it
// per attr/source).
type AttrDef struct {
	Key         string `json:"key"`                   // machine name, e.g. "body", "mention"
	Label       string `json:"label,omitempty"`       // human label for the attr dropdown, e.g. "Mention"
	Help        string `json:"help,omitempty"`        // one-line help shown under the condition row
	Placeholder string `json:"placeholder,omitempty"` // example value for the condition's value input
	// Values lists every value the attr can take, when that set is closed,
	// for the trigger editor to offer. Empty when any value is possible.
	Values []string `json:"values,omitempty"`
}

// EventTypeDef declares a (Source, Type) event kind and the complete set of
// attribute dimensions a trigger may condition on for that kind. Attrs is that full
// set: it always includes the derived views "body" and "url" (see
// eventrouter.InputEvent.Attr) plus the type's own emitted dimensions. Each
// AttrDef carries its own display copy so clients render
// labels/help/placeholders from the schema.
type EventTypeDef struct {
	Source string    `json:"source"`
	Type   string    `json:"type"`
	Label  string    `json:"label,omitempty"` // human label, e.g. "GitHub: PR Comment"
	Attrs  []AttrDef `json:"attrs,omitempty"` // complete valid attr set, including derived body/url
	// LinkTypes names the link types an event of this type's URL can name,
	// e.g. github.pr for a PR comment. Empty when the URL names no linkable
	// resource (a push's head commit).
	LinkTypes []string `json:"link_types,omitempty"`
	// Public marks a type whose events arrive without an actor, so
	// only a public trigger or link kind event entry can ever admit them:
	// selecting it requires public. Every custom event type sets it.
	Public bool `json:"public,omitempty"`
}

// LinkTypeDef describes a resource that links can name, registered by the
// integration that owns it beside its event types.
type LinkTypeDef struct {
	Name   string // e.g. "github.pr"
	Source string // the event source of the integration, e.g. "github"
	Label  string // human label, e.g. "GitHub: Pull Request"
	// Canonical returns the resource's canonical URL, and false if raw isn't
	// one. Every URL naming the same resource has the same canonical URL.
	Canonical func(raw string) (string, bool)
}

// Proto converts def to its protobuf representation.
func (def LinkTypeDef) Proto() *gritzv1.LinkTypeDef {
	return &gritzv1.LinkTypeDef{
		Name:   def.Name,
		Source: def.Source,
		Label:  def.Label,
	}
}

// ValidateEvent checks an event of this type: url must be an absolute http or
// https URL, and every attr must be declared by the type. "body" and "url"
// can't be attrs; they are derived from the event's data and URL.
func (def EventTypeDef) ValidateEvent(rawURL string, attrs map[string][]string) error {
	if rawURL == "" {
		return errors.New("url is required")
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("url %q must be an absolute http or https URL", rawURL)
	}
	for _, key := range slices.Sorted(maps.Keys(attrs)) {
		// The event's data and URL provide these, so a value sent here would
		// be silently ignored.
		if key == "body" || key == "url" {
			return fmt.Errorf("attr %q must be sent as the envelope's %q field", key, key)
		}
		if !def.HasAttr(key) {
			return fmt.Errorf("attr %q not declared by event type %q", key, def.Type)
		}
	}
	return nil
}

// HasAttr reports whether def declares an attr with the given key.
func (def EventTypeDef) HasAttr(key string) bool {
	_, ok := def.Attr(key)
	return ok
}

// Attr returns def's attr with the given key, and false if it has none.
func (def EventTypeDef) Attr(key string) (AttrDef, bool) {
	i := slices.IndexFunc(def.Attrs, func(a AttrDef) bool { return a.Key == key })
	if i < 0 {
		return AttrDef{}, false
	}
	return def.Attrs[i], true
}

// Proto converts def to its protobuf representation.
func (def EventTypeDef) Proto() *gritzv1.EventTypeDef {
	attrs := make([]*gritzv1.AttrDef, len(def.Attrs))
	for i, attr := range def.Attrs {
		attrs[i] = &gritzv1.AttrDef{
			Key:         attr.Key,
			Label:       attr.Label,
			Help:        attr.Help,
			Placeholder: attr.Placeholder,
			Values:      attr.Values,
		}
	}
	return &gritzv1.EventTypeDef{
		Source:    def.Source,
		Type:      def.Type,
		Label:     def.Label,
		Attrs:     attrs,
		LinkTypes: def.LinkTypes,
		Public:    def.Public,
	}
}

// EventTypeDefFromProto converts a protobuf EventTypeDef to a model
// EventTypeDef.
func EventTypeDefFromProto(pb *gritzv1.EventTypeDef) EventTypeDef {
	def := EventTypeDef{
		Source:    pb.GetSource(),
		Type:      pb.GetType(),
		Label:     pb.GetLabel(),
		LinkTypes: pb.GetLinkTypes(),
		Public:    pb.GetPublic(),
	}
	if len(pb.GetAttrs()) > 0 {
		def.Attrs = make([]AttrDef, len(pb.GetAttrs()))
		for i, attr := range pb.GetAttrs() {
			def.Attrs[i] = AttrDef{
				Key:         attr.GetKey(),
				Label:       attr.GetLabel(),
				Help:        attr.GetHelp(),
				Placeholder: attr.GetPlaceholder(),
				Values:      attr.GetValues(),
			}
		}
	}
	return def
}
