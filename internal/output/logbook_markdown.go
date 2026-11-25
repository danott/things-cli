package output

import (
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/danott/things-cli/internal/things"
)

// PrintLogbookMarkdown writes finished todos and projects in the format that
// Logbook, the companion app for Apple Reminders, exports, so both apps'
// histories can live side by side as plain CommonMark:
//
//	# Logbook
//
//	## 2026-10-16
//
//	- [x] Renew passport #Errand #home-projects
//
//	  Bring the old one and two photos.
//
//	- [-] Plan the week <things:///show?id=today>
//
// The rules:
//
//   - Days are `## YYYY-MM-DD` headings in local time, newest first.
//   - Completed items are `- [x]`, canceled ones `- [-]`.
//   - Tags follow the title as hashtags, spaces turned into hyphens. The
//     item's list comes last, as a lowercase hyphenated hashtag: a todo's
//     project, or its area when it has no project; a project's area.
//   - A `#` that starts a word in a title is escaped as `\#`, so it isn't read
//     back as a tag.
//   - Notes and checklists are paragraphs inside the item: a blank line, then
//     indented two spaces. Items without either stay together as a tight list.
//   - `scheme://` links are wrapped in angle brackets, CommonMark's autolink
//     form, which works for any scheme.
//
// todos must be sorted newest first, as ListLogbook returns them.
func PrintLogbookMarkdown(w io.Writer, todos []things.Todo) {
	fmt.Fprint(w, LogbookMarkdown(todos))
}

// LogbookMarkdown is PrintLogbookMarkdown as a string.
func LogbookMarkdown(todos []things.Todo) string {
	var days []string
	var day string
	var items []things.Todo
	flush := func() {
		if len(items) > 0 {
			days = append(days, "## "+day+"\n\n"+logbookItems(items))
		}
	}
	for _, t := range todos {
		d := LogbookDay(t)
		if d != day {
			flush()
			day, items = d, nil
		}
		items = append(items, t)
	}
	flush()
	return "# Logbook\n\n" + strings.Join(days, "\n\n") + "\n"
}

func logbookItems(todos []things.Todo) string {
	var b strings.Builder
	previousHadParagraphs := false
	for i, t := range todos {
		paragraphs := logbookParagraphs(t)
		if i > 0 {
			if previousHadParagraphs || len(paragraphs) > 0 {
				b.WriteString("\n\n")
			} else {
				b.WriteString("\n")
			}
		}
		b.WriteString(logbookItemLine(t))
		for _, p := range paragraphs {
			b.WriteString("\n\n" + indented(p))
		}
		previousHadParagraphs = len(paragraphs) > 0
	}
	return b.String()
}

func logbookItemLine(t things.Todo) string {
	check := "x"
	if t.Status == things.StatusCanceled {
		check = "-"
	}
	title := strings.Join(strings.Fields(t.Name), " ")
	if title == "" {
		title = "Untitled"
	} else {
		title = escapingHashtags(bracketingLinks(title))
	}
	line := "- [" + check + "] " + title
	for _, tag := range logbookTags(t.TagNames) {
		line += " #" + strings.Join(strings.Fields(tag), "-")
	}
	list := t.ProjectName
	if list == "" {
		list = t.AreaName
	}
	if tag := Hashtag(list); tag != "" {
		line += " " + tag
	}
	return line
}

func logbookParagraphs(t things.Todo) []string {
	var paragraphs []string
	if notes := strings.TrimSpace(t.Notes); notes != "" {
		paragraphs = append(paragraphs, bracketingLinks(notes))
	}
	if len(t.ChecklistItems) > 0 {
		var lines []string
		for _, item := range t.ChecklistItems {
			check := " "
			switch item.Status {
			case things.StatusCompleted:
				check = "x"
			case things.StatusCanceled:
				check = "-"
			}
			name := strings.Join(strings.Fields(item.Name), " ")
			if name == "" {
				continue
			}
			lines = append(lines, "- ["+check+"] "+bracketingLinks(name))
		}
		if len(lines) > 0 {
			paragraphs = append(paragraphs, strings.Join(lines, "\n"))
		}
	}
	return paragraphs
}

// logbookTags splits a comma-joined tag list and sorts it by name.
func logbookTags(joined string) []string {
	var tags []string
	for _, tag := range strings.Split(joined, ",") {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags = append(tags, tag)
		}
	}
	sort.SliceStable(tags, func(i, j int) bool {
		return strings.ToLower(tags[i]) < strings.ToLower(tags[j])
	})
	return tags
}

// LogbookDay is the local day (YYYY-MM-DD) a finished item is filed under.
func LogbookDay(t things.Todo) string {
	return logbookStopTime(t).Local().Format("2006-01-02")
}

func logbookStopTime(t things.Todo) time.Time {
	if t.CompletionDate != nil {
		return *t.CompletionDate
	}
	if t.CancellationDate != nil {
		return *t.CancellationDate
	}
	return time.Time{}
}

// indented indents every non-blank line to the item's content column. It
// drops trailing whitespace too, since two trailing spaces are a hard line
// break in Markdown.
func indented(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		if line == "" {
			lines[i] = ""
		} else {
			lines[i] = "  " + line
		}
	}
	return strings.Join(lines, "\n")
}

// Hashtag turns a name into a tag the way Logbook does for Reminders lists:
// `Home Projects` → `#home-projects`, `Mom's Birthday` → `#moms-birthday`.
// Empty when nothing taggable is left, as with an emoji-only name.
func Hashtag(name string) string {
	name = strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(name))
	words := strings.FieldsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	if len(words) == 0 {
		return ""
	}
	return "#" + strings.Join(words, "-")
}

// escapingHashtags escapes a `#` that starts a word, so title text like
// `Archive #team-channel` isn't read back as a tag.
func escapingHashtags(text string) string {
	runes := []rune(text)
	var b strings.Builder
	for i, r := range runes {
		startsWord := i == 0 || unicode.IsSpace(runes[i-1]) || runes[i-1] == '('
		followed := i+1 < len(runes) && !unicode.IsSpace(runes[i+1])
		if r == '#' && startsWord && followed {
			b.WriteString(`\`)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// linkPattern finds `scheme://…` links for any scheme, like Logbook's
// Linkify. Leftmost matching starts each match at the beginning of its
// scheme, so no lookbehind is needed.
var linkPattern = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.\-]*://[^\s<>"]+`)

// bracketingLinks wraps bare `scheme://` links in angle brackets so every
// CommonMark renderer makes them clickable. Links already in `<…>` or in a
// `[text](…)` link are left alone.
func bracketingLinks(text string) string {
	var b strings.Builder
	cursor := 0
	for _, m := range linkPattern.FindAllStringIndex(text, -1) {
		start, end := m[0], trimmedLinkEnd(text, m[0], m[1])
		if end <= start {
			continue
		}
		preceding := text[:start]
		b.WriteString(text[cursor:start])
		if strings.HasSuffix(preceding, "<") || strings.HasSuffix(preceding, "](") {
			b.WriteString(text[start:end])
		} else {
			b.WriteString("<" + text[start:end] + ">")
		}
		cursor = end
	}
	b.WriteString(text[cursor:])
	return b.String()
}

// trimmedLinkEnd drops trailing punctuation, and closing brackets that aren't
// part of the link, as in "(see https://example.com).".
func trimmedLinkEnd(text string, start, end int) int {
	for end > start {
		link := text[start:end]
		last, size := lastRune(link)
		candidate := link[:len(link)-size]
		switch {
		case strings.ContainsRune(".,;:!?'\"’”", last):
			end -= size
		case last == ')' && strings.Count(candidate, "(") < strings.Count(candidate, ")")+1:
			end -= size
		case last == ']' && strings.Count(candidate, "[") < strings.Count(candidate, "]")+1:
			end -= size
		default:
			return end
		}
	}
	return end
}

func lastRune(s string) (rune, int) {
	runes := []rune(s)
	r := runes[len(runes)-1]
	return r, len(string(r))
}
