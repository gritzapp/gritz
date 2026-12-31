// Package agentprompt renders the bootstrap prompt sent to the agent. It takes
// its inputs as parameters so it depends only on the proto package and not on
// internal/agent (avoiding an import cycle).
package agentprompt

import (
	"cmp"
	_ "embed"
	"strconv"
	"strings"
	"text/template"

	gritzv1 "github.com/gritzapp/gritz/internal/proto/gritz/v1"
)

// renderHeader renders the task header block: the `# Task {id} · {name}` title
// plus the workspace and task url lines, the task's A2A context ID, and the
// URL of its agent's A2A card when a2aCardURL isn't empty. It deliberately omits status
// — a task reading this prompt is by definition running, so status is noise (see
// docs/src/content/docs/proposals/implemented/hybrid-prompt-rendering.md). The
// returned block has no trailing newline; callers join blocks with blank lines.
// Nil-safe via the proto getters.
func renderHeader(task *gritzv1.Task, a2aCardURL string) string {
	var b strings.Builder
	b.WriteString("# Task " + strconv.FormatInt(task.GetId(), 10) + " · " + task.GetName() + "\n\n")
	b.WriteString("- Workspace: " + task.GetWorkspace() + "\n")
	b.WriteString("- Task: " + task.GetUrl())
	if id := task.GetContextId(); id != "" {
		b.WriteString("\n- A2A context ID: " + id + " (this task's permanent address: another task in your org sends work to this task by passing it to gritz:send_a2a_message as context_id)")
	}
	if a2aCardURL != "" {
		b.WriteString("\n- A2A card: " + a2aCardURL + " (a client outside gritz starts from this agent card, and sends work to this task with an A2A message whose contextId is the context ID above)")
	}
	return b.String()
}

// renderLink renders a task's standing link through the shared linkBlock
// formatter, so a link listed under the first-run brief reads like the same
// link rendered inline as an event's link arm. A disabled link keeps its
// `Link` heading and creation time, and shows its kind as disabled. Registered as the renderLink
// template func; the init branch loops over Options.Links. Nil-safe via the
// proto getters.
func renderLink(link *gritzv1.TaskLink) string {
	return linkBlock("Link",
		link.GetTitle(), formatEventTime(link.GetCreatedAt()),
		link.GetRelevance(), link.GetUrl(), link.GetId(), link.GetKind(), link.GetDisabledAt() != nil)
}

// renderLinkKind renders one of the agent's link kinds as a list item: the
// kind's name (the value create_link takes), its link type, its claim when it
// has one, and its description when it has one, collapsed onto the line. Registered as the renderLinkKind template func; the init branch
// loops over Options.LinkKinds.
func renderLinkKind(kind *gritzv1.AgentLink) string {
	name := cmp.Or(kind.GetKind(), kind.GetType())
	line := "- `" + name + "`: " + kind.GetType()
	if claim := kind.GetClaim(); claim != "" {
		line += ", claim `" + claim + "`"
	}
	if desc := strings.Join(strings.Fields(kind.GetDescription()), " "); desc != "" {
		line += " — " + desc
	}
	return line
}

//go:embed PROMPT.md
var promptText string

var promptTemplate = template.Must(
	template.New("prompt").Funcs(template.FuncMap{
		"renderEvent":    renderEvent,
		"renderHeader":   renderHeader,
		"renderLink":     renderLink,
		"renderLinkKind": renderLinkKind,
	}).Parse(promptText),
)

// Options are the inputs to Render.
type Options struct {
	// Started reports whether the task has run before. The first run renders the
	// task brief; a subsequent run renders the wake branch.
	Started bool
	// Prompt is the workspace prompt appended at the end, if any.
	Prompt string

	// Task carries the id and name rendered into the wake header line
	// (`# Task {id} · {name}`) and the full first-run header (renderHeader). It is
	// the task the driver already fetched at the top of the run, so neither path
	// needs an extra fetch. The proto getters are nil-safe, so a nil Task renders
	// zero values rather than panicking.
	Task *gritzv1.Task
	// A2ACardURL is the URL of the A2A card of the task's agent, for the
	// first-run header; empty when the agent isn't published over A2A.
	A2ACardURL string

	// Events is the task's event stream, looped once by the shared template loop and
	// rendered as markdown blocks via the renderEvent func. On a wake it is the
	// to-agent events drained since the saved cursor; on the first run
	// it is the brief's full event stream. It is empty on a wake with nothing
	// pending, in which case nothing is injected.
	Events []*gritzv1.Event

	// Links are the task's standing links, rendered at the end of the first-run
	// brief via the renderLink func. They are init-only: a wake resumes the same
	// session, which already saw the links on its first turn.
	Links []*gritzv1.TaskLink

	// LinkKinds are the link kinds of the task's agent, listed in the first-run
	// brief's how-to-work section so the agent knows which kind to pass to
	// create_link. Init-only, like Links.
	LinkKinds []*gritzv1.AgentLink
}

// Render builds the bootstrap prompt sent to the agent from opts.
func Render(opts Options) (string, error) {
	var b strings.Builder
	if err := promptTemplate.Execute(&b, opts); err != nil {
		return "", err
	}
	return b.String(), nil
}
