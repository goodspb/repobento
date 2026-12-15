package extract

import (
	"html"
	"regexp"
	"strings"
)

var (
	reLinkedImage = regexp.MustCompile(`\[!\[[^\]]*\]\([^)]*\)\]\([^)]*\)`)
	reImage       = regexp.MustCompile(`!\[[^\]]*\](\([^)]*\)|\[[^\]]*\])`)
	reLink        = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	reRefLink     = regexp.MustCompile(`\[([^\]]+)\]\[[^\]]*\]`)
	reHTMLTag     = regexp.MustCompile(`</?[a-zA-Z][^>]*>`)
	reEmphasis    = regexp.MustCompile("\\*\\*|__|~~|`|\\*")
	reSpaces      = regexp.MustCompile(`\s+`)

	reATXHeading  = regexp.MustCompile(`^#{1,6}(\s|$)`)
	reHTMLHeading = regexp.MustCompile(`(?i)^<h[1-6][\s>]`)
	reSetext      = regexp.MustCompile(`^(=+|-+)$`)
	reRule        = regexp.MustCompile(`^((\*\s*){3,}|(-\s*){3,}|(_\s*){3,})$`)
	reFence       = regexp.MustCompile("^(```|~~~)")
	reQuote       = regexp.MustCompile(`^>+\s?`)
	reListMarker  = regexp.MustCompile(`^([-*+]|\d+[.)])\s+`)
	// reNavItem matches list items that are nothing but a link, as in a table of contents.
	reNavItem = regexp.MustCompile(`^([-*+]|\d+[.)])\s+\[[^\]]*\]\([^)]*\)$`)
)

// cleanInline strips Markdown/HTML syntax and badges, leaving plain text.
func cleanInline(s string) string {
	s = reLinkedImage.ReplaceAllString(s, "")
	s = reImage.ReplaceAllString(s, "")
	s = reLink.ReplaceAllString(s, "$1")
	s = reRefLink.ReplaceAllString(s, "$1")
	s = reHTMLTag.ReplaceAllString(s, "")
	s = reEmphasis.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

// paragraphs returns the cleaned, non-empty prose paragraphs of a Markdown
// (or reStructuredText-ish) document, in order. Headings, code blocks,
// comments, tables, rules and front matter are skipped.
func paragraphs(doc string) []string {
	p := paraParser{}
	lines := strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "\n")
	lines = skipFrontMatter(lines)
	for _, line := range lines {
		p.feed(strings.TrimSpace(line))
	}
	p.flush()
	return p.out
}

type paraParser struct {
	out       []string
	cur       []string
	inFence   bool
	inComment bool
	navOnly   bool // every line of cur is a link-only list item
}

func (p *paraParser) feed(t string) {
	switch {
	case p.inComment:
		if strings.Contains(t, "-->") {
			p.inComment = false
		}
	case p.inFence:
		if reFence.MatchString(t) {
			p.inFence = false
		}
	case reFence.MatchString(t):
		p.flush()
		p.inFence = true
	case strings.HasPrefix(t, "<!--"):
		p.flush()
		p.inComment = !strings.Contains(t, "-->")
	case t == "":
		p.flush()
	case len(p.cur) > 0 && reSetext.MatchString(t):
		p.cur = nil // the pending lines were a setext heading
	case reATXHeading.MatchString(t), reHTMLHeading.MatchString(t),
		reRule.MatchString(t), strings.HasPrefix(t, "|"), strings.HasPrefix(t, ".. "):
		p.flush()
	default:
		isNav := reNavItem.MatchString(t)
		p.navOnly = isNav && (len(p.cur) == 0 || p.navOnly)
		t = reQuote.ReplaceAllString(t, "")
		t = reListMarker.ReplaceAllString(t, "")
		p.cur = append(p.cur, t)
	}
}

func (p *paraParser) flush() {
	if len(p.cur) == 0 {
		return
	}
	if p.navOnly {
		p.cur = nil
		return
	}
	if s := cleanInline(strings.Join(p.cur, " ")); s != "" {
		p.out = append(p.out, s)
	}
	p.cur = nil
}

func skipFrontMatter(lines []string) []string {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return lines
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			return lines[i+1:]
		}
	}
	return lines
}

// truncate shortens s to at most max runes, preferring a word boundary,
// and appends an ellipsis when it cuts.
func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := r[:max-1]
	// Prefer breaking at a space if one is reasonably close to the end.
	for i := len(cut) - 1; i >= len(cut)*3/4; i-- {
		if cut[i] == ' ' {
			cut = cut[:i]
			break
		}
	}
	return strings.TrimRight(string(cut), " ,.;:，。；：") + "…"
}
