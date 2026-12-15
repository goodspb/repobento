// Package install adds and removes the repobento block in agent CLIs' global
// instruction files.
package install

import (
	"errors"
	"fmt"
	"strings"
)

const (
	BeginMarker = "<!-- repobento:begin -->"
	EndMarker   = "<!-- repobento:end -->"
)

// ErrMalformed means the markers are unbalanced or repeated; repobento will
// not guess which text it owns.
var ErrMalformed = errors.New("malformed repobento markers")

// span locates the block: doc[start:end] runs from the begin marker through
// the end marker, excluding the end marker's line break.
type span struct{ start, end int }

// Upsert inserts the block with body, or replaces an existing one in place.
//
// Appending follows a rule Remove can invert exactly: one "\n" goes between
// the old text and the block, which yields a blank line when the text
// already ended in a newline and just a line break when it did not.
func Upsert(doc, body string) (string, error) {
	blk := BeginMarker + "\n" + strings.TrimRight(body, "\n") + "\n" + EndMarker
	sp, found, err := locate(doc)
	if err != nil {
		return "", err
	}
	if found {
		return doc[:sp.start] + blk + doc[sp.end:], nil
	}
	if doc == "" {
		return blk + "\n", nil
	}
	return doc + "\n" + blk + "\n", nil
}

// Remove deletes the block and the separator Upsert added. It reports
// whether a block was present.
func Remove(doc string) (string, bool, error) {
	sp, found, err := locate(doc)
	if err != nil || !found {
		return doc, false, err
	}
	end := sp.end
	if end < len(doc) && doc[end] == '\n' {
		end++
	}
	before, after := doc[:sp.start], doc[end:]
	switch {
	case after == "":
		before = strings.TrimSuffix(before, "\n")
	case strings.HasSuffix(before, "\n\n") && strings.HasPrefix(after, "\n"):
		after = after[1:]
	}
	return before + after, true, nil
}

// BlockBody returns the text between the markers.
func BlockBody(doc string) (string, bool) {
	sp, found, err := locate(doc)
	if err != nil || !found {
		return "", false
	}
	inner := doc[sp.start:sp.end]
	inner = inner[strings.Index(inner, "\n")+1 : strings.LastIndex(inner, "\n")]
	return strings.ReplaceAll(inner, "\r", ""), true
}

func locate(doc string) (span, bool, error) {
	begins := markerLines(doc, BeginMarker)
	ends := markerLines(doc, EndMarker)
	switch {
	case len(begins) == 0 && len(ends) == 0:
		return span{}, false, nil
	case len(begins) != 1 || len(ends) != 1:
		return span{}, false, fmt.Errorf("%w: found %d begin and %d end markers", ErrMalformed, len(begins), len(ends))
	case ends[0].start < begins[0].start:
		return span{}, false, fmt.Errorf("%w: end marker precedes begin marker", ErrMalformed)
	}
	return span{start: begins[0].start, end: ends[0].end}, true, nil
}

// markerLines finds lines consisting of marker (ignoring surrounding
// whitespace). Each span covers the line without its "\n".
func markerLines(doc, marker string) []span {
	var out []span
	start := 0
	for start <= len(doc) {
		nl := strings.IndexByte(doc[start:], '\n')
		end := len(doc)
		if nl >= 0 {
			end = start + nl
		}
		if strings.TrimSpace(doc[start:end]) == marker {
			out = append(out, span{start: start, end: end})
		}
		if nl < 0 {
			break
		}
		start = end + 1
	}
	return out
}
