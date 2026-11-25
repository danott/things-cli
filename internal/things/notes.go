package things

import "strings"

// AppendedNotes adds text to existing notes as its own paragraph, after a
// blank line, the way MCP append_note and `things todo note` do. It trims
// text. notes is the whole result, for writes that set notes outright (JXA);
// appendValue is what to send as the URL scheme's append-notes, since
// Things puts one line break before appended notes itself.
func AppendedNotes(existing, text string) (notes, appendValue string) {
	text = strings.TrimSpace(text)
	if strings.TrimSpace(existing) == "" {
		return text, text
	}
	return existing + "\n\n" + text, "\n" + text
}
