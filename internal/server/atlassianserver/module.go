package atlassianserver

import "go.uber.org/fx"

// Module provides the Atlassian server from the supplied Config. Include it
// only when Atlassian is configured.
var Module = fx.Module("atlassianserver", fx.Provide(New))
