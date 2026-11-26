// Package skills embeds the agent skills that ship with things-cli, so
// `things skill install` writes the skill that matches the binary.
package skills

import "embed"

// FS holds each shipped skill as a directory of its own, such as things/SKILL.md.
//
//go:embed things
var FS embed.FS
