package workspace

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// This file edits JSON-with-comments documents (VS Code workspace files,
// Claude Code settings) as text: it locates values by byte offset and
// splices in new text, so comments, formatting and unrelated keys survive
// byte for byte.

// errJSONC reports a document repobento cannot parse and therefore will not edit.
var errJSONC = errors.New("not valid JSON")

const maxNesting = 512

type nodeKind int

const (
	kindObject nodeKind = iota
	kindArray
	kindString
	kindLiteral
)

// node is a parsed value; doc[start:end] is its exact source text.
type node struct {
	kind       nodeKind
	start, end int
	members    []member // objects
	elems      []*node  // arrays
}

// member is an object entry; keyStart is the offset of its opening quote.
type member struct {
	key      string
	keyStart int
	value    *node
}

type parser struct {
	s     string
	i     int
	depth int
}

// parseJSONC parses a whole document whose top-level value must be an object.
func parseJSONC(doc string) (*node, error) {
	p := &parser{s: doc}
	if err := p.skip(); err != nil {
		return nil, err
	}
	root, err := p.value()
	if err != nil {
		return nil, err
	}
	if err := p.skip(); err != nil {
		return nil, err
	}
	if p.i != len(p.s) {
		return nil, p.fail("unexpected text after the top-level value")
	}
	if root.kind != kindObject {
		return nil, fmt.Errorf("%w: top-level value is not an object", errJSONC)
	}
	return root, nil
}

func (p *parser) fail(msg string) error {
	line := 1 + strings.Count(p.s[:min(p.i, len(p.s))], "\n")
	return fmt.Errorf("%w: line %d: %s", errJSONC, line, msg)
}

// skip consumes whitespace and comments.
func (p *parser) skip() error {
	for p.i < len(p.s) {
		switch c := p.s[p.i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			p.i++
		case strings.HasPrefix(p.s[p.i:], "//"):
			nl := strings.IndexByte(p.s[p.i:], '\n')
			if nl < 0 {
				p.i = len(p.s)
			} else {
				p.i += nl + 1
			}
		case strings.HasPrefix(p.s[p.i:], "/*"):
			end := strings.Index(p.s[p.i+2:], "*/")
			if end < 0 {
				return p.fail("unterminated comment")
			}
			p.i += end + 4
		default:
			return nil
		}
	}
	return nil
}

func (p *parser) value() (*node, error) {
	if p.i >= len(p.s) {
		return nil, p.fail("unexpected end of document")
	}
	switch p.s[p.i] {
	case '{':
		return p.container(kindObject, '}')
	case '[':
		return p.container(kindArray, ']')
	case '"':
		start := p.i
		if err := p.str(); err != nil {
			return nil, err
		}
		return &node{kind: kindString, start: start, end: p.i}, nil
	}
	return p.literal()
}

// container parses an object or array; a trailing comma is allowed.
func (p *parser) container(kind nodeKind, closer byte) (*node, error) {
	if p.depth++; p.depth > maxNesting {
		return nil, p.fail("nested too deeply")
	}
	defer func() { p.depth-- }()
	n := &node{kind: kind, start: p.i}
	p.i++
	for {
		if err := p.skip(); err != nil {
			return nil, err
		}
		if p.i < len(p.s) && p.s[p.i] == closer {
			p.i++
			n.end = p.i
			return n, nil
		}
		if err := p.entry(n); err != nil {
			return nil, err
		}
		if err := p.skip(); err != nil {
			return nil, err
		}
		switch {
		case p.i < len(p.s) && p.s[p.i] == ',':
			p.i++
		case p.i < len(p.s) && p.s[p.i] == closer:
		default:
			return nil, p.fail(fmt.Sprintf("expected ',' or '%c'", closer))
		}
	}
}

func (p *parser) entry(n *node) error {
	if n.kind == kindArray {
		v, err := p.value()
		if err != nil {
			return err
		}
		n.elems = append(n.elems, v)
		return nil
	}
	if p.i >= len(p.s) || p.s[p.i] != '"' {
		return p.fail("expected a quoted key")
	}
	keyStart := p.i
	if err := p.str(); err != nil {
		return err
	}
	var key string
	if err := json.Unmarshal([]byte(p.s[keyStart:p.i]), &key); err != nil {
		return p.fail("invalid key")
	}
	if err := p.skip(); err != nil {
		return err
	}
	if p.i >= len(p.s) || p.s[p.i] != ':' {
		return p.fail("expected ':'")
	}
	p.i++
	if err := p.skip(); err != nil {
		return err
	}
	v, err := p.value()
	if err != nil {
		return err
	}
	n.members = append(n.members, member{key: key, keyStart: keyStart, value: v})
	return nil
}

// str consumes a string starting at its opening quote.
func (p *parser) str() error {
	for j := p.i + 1; j < len(p.s); j++ {
		switch c := p.s[j]; {
		case c == '\\':
			j++
		case c == '"':
			if !json.Valid([]byte(p.s[p.i : j+1])) {
				return p.fail("invalid string")
			}
			p.i = j + 1
			return nil
		case c < 0x20:
			return p.fail("control character in string")
		}
	}
	return p.fail("unterminated string")
}

func (p *parser) literal() (*node, error) {
	start := p.i
	for p.i < len(p.s) && strings.IndexByte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789+-.", p.s[p.i]) >= 0 {
		p.i++
	}
	if p.i == start || !json.Valid([]byte(p.s[start:p.i])) {
		return nil, p.fail("invalid value")
	}
	return &node{kind: kindLiteral, start: start, end: p.i}, nil
}

// find returns the index of key among the object's members, or -1.
func (n *node) find(key string) int {
	for i, m := range n.members {
		if m.key == key {
			return i
		}
	}
	return -1
}

// stringElems decodes an array of strings.
func (n *node) stringElems(doc string) ([]string, error) {
	if n.kind != kindArray {
		return nil, fmt.Errorf("%w: expected an array", errJSONC)
	}
	out := make([]string, 0, len(n.elems))
	for _, e := range n.elems {
		var s string
		if e.kind != kindString || json.Unmarshal([]byte(doc[e.start:e.end]), &s) != nil {
			return nil, fmt.Errorf("%w: expected an array of strings", errJSONC)
		}
		out = append(out, s)
	}
	return out, nil
}

// replaceValue swaps a value's source text for text.
func replaceValue(doc string, v *node, text string) string {
	return doc[:v.start] + text + doc[v.end:]
}

// insertMember adds key as the first member of obj. Inserting first, right
// after the brace, lets removeMember restore the original bytes exactly.
func insertMember(doc string, obj *node, key string, value any) (string, error) {
	outer := lineIndent(doc, obj.start)
	indent := outer + "  "
	if len(obj.members) > 0 {
		if ind, ok := ownLineIndent(doc, obj.members[0].keyStart); ok {
			indent = ind
		}
	}
	text, err := renderJSON(value, indent)
	if err != nil {
		return "", err
	}
	k, _ := json.Marshal(key)
	entry := "\n" + indent + string(k) + ": " + text
	if len(obj.members) > 0 {
		entry += ","
	} else {
		entry += "\n" + outer
		// Drop whatever sat between the braces (whitespace, comments).
		return doc[:obj.start+1] + entry + doc[obj.end-1:], nil
	}
	return doc[:obj.start+1] + entry + doc[obj.start+1:], nil
}

// removeMember deletes obj.members[i] with its separating comma.
func removeMember(doc string, obj *node, i int) string {
	ms := obj.members
	switch {
	case len(ms) == 1:
		return doc[:obj.start] + "{}" + doc[obj.end:]
	case i == 0:
		// Inverse of insertMember: from the brace through this member's comma.
		return doc[:obj.start+1] + doc[afterComma(doc, ms[0].value.end):]
	case i < len(ms)-1:
		return doc[:ms[i].keyStart] + doc[ms[i+1].keyStart:]
	}
	// Last of several: cut from the end of the previous value, which takes
	// the previous comma, through this member and any trailing comma.
	return doc[:ms[i-1].value.end] + doc[afterComma(doc, ms[i].value.end):]
}

// afterComma returns the offset just past a comma that follows end (across
// whitespace and comments), or end itself when there is none.
func afterComma(doc string, end int) int {
	p := &parser{s: doc, i: end}
	if p.skip() == nil && p.i < len(doc) && doc[p.i] == ',' {
		return p.i + 1
	}
	return end
}

// renderJSON marshals v with two-space indentation; continuation lines are
// prefixed with indent so the value lines up where it is inserted.
func renderJSON(v any, indent string) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent(indent, "  ")
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("encode JSON: %w", err)
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// lineIndent returns the leading whitespace of the line containing offset.
func lineIndent(doc string, offset int) string {
	start := strings.LastIndexByte(doc[:offset], '\n') + 1
	end := start
	for end < len(doc) && (doc[end] == ' ' || doc[end] == '\t') {
		end++
	}
	return doc[start:end]
}

// ownLineIndent returns the indentation before offset when only whitespace
// precedes it on its line.
func ownLineIndent(doc string, offset int) (string, bool) {
	start := strings.LastIndexByte(doc[:offset], '\n') + 1
	if strings.Trim(doc[start:offset], " \t") != "" {
		return "", false
	}
	return doc[start:offset], true
}
