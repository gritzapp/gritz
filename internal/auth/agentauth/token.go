package agentauth

// Capability flags grant tasks additional capabilities beyond their own task
// data. They are capabilities of the task's sandbox, not authscope grammar
// scopes.
const (
	// CapabilityGitHubToken allows issuing GitHub App installation tokens via
	// the CreateGitHubToken RPC.
	CapabilityGitHubToken = "github_token"
)

// ValidCapability reports whether capability is a capability a workspace may
// declare and a caller may request for a task's token.
func ValidCapability(capability string) bool {
	switch capability {
	case CapabilityGitHubToken:
		return true
	default:
		return false
	}
}
