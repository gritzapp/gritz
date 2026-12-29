package agentauth

// Capability flags grant tasks additional capabilities beyond their own task
// data. They are workspace-level capabilities, not authscope grammar scopes.
const (
	// CapabilityGitHubToken allows issuing GitHub App installation tokens via
	// the CreateGitHubToken RPC.
	CapabilityGitHubToken = "github_token"
	// CapabilityA2A allows updating A2A tasks via the UpdateA2ATask RPC.
	CapabilityA2A = "a2a"
)

// ValidCapability reports whether capability is a recognized capability flag.
func ValidCapability(capability string) bool {
	switch capability {
	case CapabilityGitHubToken, CapabilityA2A:
		return true
	default:
		return false
	}
}
