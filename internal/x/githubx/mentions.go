package githubx

import (
	"regexp"
	"strings"
)

// mentionRe locates a GitHub @mention: an "@" preceded by start-of-string,
// whitespace, or "(", capturing the login. The match ends at the first
// character that can't be part of a login, so any punctuation after it ("@alice:",
// "@alice—") ends the mention. A trailing "/" is checked separately (see
// Mentions) rather than matched here so a consumed trailing character can't hide
// an adjacent mention like "@alice @bob".
var mentionRe = regexp.MustCompile(`(?:^|[\s(])@([A-Za-z0-9-]+)`)

// Mentions returns the GitHub logins @mentioned in text, lowercased, in order of
// appearance. A login followed by "/" is a team reference ("@org/team") rather
// than a mention of "org". It returns nil when text mentions no one.
func Mentions(text string) []string {
	var logins []string
	for _, loc := range mentionRe.FindAllStringSubmatchIndex(text, -1) {
		end := loc[3] // end index of the captured login
		if end < len(text) && text[end] == '/' {
			continue
		}
		logins = append(logins, strings.ToLower(text[loc[2]:end]))
	}
	return logins
}
