package workspace

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestParseJSONC(t *testing.T) {
	valid := []struct{ name, doc string }{
		{"plain", `{"a": 1, "b": [true, null, "x"], "c": {"d": -1.5e3}}`},
		{"line comments", "// head\n{\n  \"a\": 1, // after\n  // own line\n  \"b\": 2\n}\n"},
		{"block comments", `/* a */ { /* b */ "a" /* c */ : /* d */ 1 /* e */ }`},
		{"trailing commas", `{"a": [1, 2,], "b": {"c": 1,},}`},
		{"comment markers in strings", `{"url": "http://x//y", "c": "/* not */", "q": "say \"hi\""}`},
		{"empty", `{}`},
		{"unicode", `{"名": "值 é"}`},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := parseJSONC(tt.doc); err != nil {
				t.Fatalf("parseJSONC: %v", err)
			}
		})
	}

	invalid := []struct{ name, doc string }{
		{"empty doc", ``},
		{"array root", `[1]`},
		{"unclosed object", `{"a": 1`},
		{"unclosed string", `{"a": "x}`},
		{"unclosed comment", `{"a": 1 /* x }`},
		{"missing comma", `{"a": 1 "b": 2}`},
		{"bare key", `{a: 1}`},
		{"missing colon", `{"a" 1}`},
		{"bad literal", `{"a": nope}`},
		{"double comma", `{"a": 1,, "b": 2}`},
		{"trailing text", `{} x`},
		{"bad escape", `{"a": "\q"}`},
		{"newline in string", "{\"a\": \"x\ny\"}"},
		{"too deep", strings.Repeat("[", maxNesting+1)},
	}
	for _, tt := range invalid {
		t.Run("invalid "+tt.name, func(t *testing.T) {
			doc := tt.doc
			if tt.name == "too deep" {
				doc = `{"a": ` + doc
			}
			if _, err := parseJSONC(doc); !errors.Is(err, errJSONC) {
				t.Fatalf("parseJSONC(%q) error = %v, want errJSONC", doc, err)
			}
		})
	}
}

func TestParseJSONCMembers(t *testing.T) {
	doc := `{"folders": [{"path": "."}], /* c */ "settings": {"x": "y"}}`
	root, err := parseJSONC(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(root.members) != 2 || root.find("settings") != 1 || root.find("nope") != -1 {
		t.Fatalf("members = %+v", root.members)
	}
	f := root.members[0].value
	if got := doc[f.start:f.end]; got != `[{"path": "."}]` {
		t.Errorf("folders span = %q", got)
	}
}

func TestStringElems(t *testing.T) {
	doc := `{"a": ["x", "y\"z", /* c */ "w",], "b": [1], "c": {}}`
	root, err := parseJSONC(doc)
	if err != nil {
		t.Fatal(err)
	}
	got, err := root.members[0].value.stringElems(doc)
	if err != nil || strings.Join(got, "|") != `x|y"z|w` {
		t.Errorf("stringElems = %q, %v", got, err)
	}
	for _, i := range []int{1, 2} {
		if _, err := root.members[i].value.stringElems(doc); err == nil {
			t.Errorf("member %d: want error", i)
		}
	}
}

func TestInsertAndRemoveMember(t *testing.T) {
	tests := []struct{ name, doc, want string }{
		{
			"empty object",
			"{}",
			"{\n  \"k\": [\n    \"v\"\n  ]\n}",
		},
		{
			"empty object with comment",
			"{ /* nothing */ }",
			"{\n  \"k\": [\n    \"v\"\n  ]\n}",
		},
		{
			"before existing members",
			"// keep me\n{\n    \"a\": 1 // note\n}\n",
			"// keep me\n{\n    \"k\": [\n      \"v\"\n    ],\n    \"a\": 1 // note\n}\n",
		},
		{
			"single line object",
			`{"a": 1}`,
			"{\n  \"k\": [\n    \"v\"\n  ],\"a\": 1}",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := parseJSONC(tt.doc)
			if err != nil {
				t.Fatal(err)
			}
			got, err := insertMember(tt.doc, root, "k", []string{"v"})
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("insert:\n got %q\nwant %q", got, tt.want)
			}
			root2, err := parseJSONC(got)
			if err != nil {
				t.Fatalf("inserted document does not parse: %v", err)
			}
			back := removeMember(got, root2, root2.find("k"))
			// Removing from an originally non-empty object restores it exactly.
			if len(root.members) > 0 && back != tt.doc {
				t.Errorf("remove:\n got %q\nwant %q", back, tt.doc)
			}
			if len(root.members) == 0 && back != "{}" {
				t.Errorf("remove from single-member object = %q", back)
			}
		})
	}
}

func TestRemoveMember(t *testing.T) {
	tests := []struct {
		name, doc string
		key       string
		want      string
	}{
		{"first", `{"a": 1, "b": 2}`, "a", `{ "b": 2}`},
		{"first multi-line", "{\n  \"a\": 1,\n  \"b\": 2\n}", "a", "{\n  \"b\": 2\n}"},
		{"middle", `{"a": 1, "b": 2, "c": 3}`, "b", `{"a": 1, "c": 3}`},
		{"last", "{\n  \"a\": 1,\n  \"b\": 2\n}", "b", "{\n  \"a\": 1\n}"},
		{"last with trailing comma", `{"a": 1, "b": 2,}`, "b", `{"a": 1}`},
		{"last with comment before comma", `{"a": 1, "b": 2 /* x */ ,}`, "b", `{"a": 1}`},
		{"only", `{"a": 1}`, "a", `{}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, err := parseJSONC(tt.doc)
			if err != nil {
				t.Fatal(err)
			}
			got := removeMember(tt.doc, root, root.find(tt.key))
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if _, err := parseJSONC(got); err != nil {
				t.Errorf("result does not parse: %v", err)
			}
		})
	}
}

func TestReplaceValueKeepsComments(t *testing.T) {
	doc := "{\n  // folders below\n  \"folders\": [ /* old */ ],\n  \"settings\": {} // tail\n}\n"
	root, err := parseJSONC(doc)
	if err != nil {
		t.Fatal(err)
	}
	got := replaceValue(doc, root.members[0].value, `["new"]`)
	want := "{\n  // folders below\n  \"folders\": [\"new\"],\n  \"settings\": {} // tail\n}\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRenderJSONNoHTMLEscape(t *testing.T) {
	got, err := renderJSON(map[string]string{"p": "a<b>&c"}, "  ")
	if err != nil || got != "{\n    \"p\": \"a<b>&c\"\n  }" {
		t.Errorf("renderJSON = %q, %v", got, err)
	}
}

// FuzzParseJSONC checks that the parser never panics, and that whatever it
// accepts becomes valid JSON once comments and trailing commas are gone.
func FuzzParseJSONC(f *testing.F) {
	for _, s := range []string{`{}`, `{"a": [1, {"b": "c"},], // x` + "\n}", `{"a" /* c */ : "//"}`, `{"a": 1e5}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, doc string) {
		root, err := parseJSONC(doc)
		if err != nil {
			return
		}
		if !json.Valid([]byte(standardize(doc, root))) {
			t.Fatalf("accepted %q but its standard form is invalid", doc)
		}
	})
}

// standardize rebuilds a parsed document as plain JSON from its spans.
func standardize(doc string, n *node) string {
	var b strings.Builder
	switch n.kind {
	case kindObject:
		b.WriteByte('{')
		for i, m := range n.members {
			if i > 0 {
				b.WriteByte(',')
			}
			k, _ := json.Marshal(m.key)
			b.Write(k)
			b.WriteByte(':')
			b.WriteString(standardize(doc, m.value))
		}
		b.WriteByte('}')
	case kindArray:
		b.WriteByte('[')
		for i, e := range n.elems {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(standardize(doc, e))
		}
		b.WriteByte(']')
	default:
		b.WriteString(doc[n.start:n.end])
	}
	return b.String()
}
