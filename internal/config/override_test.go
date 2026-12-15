package config

import (
	"reflect"
	"testing"

	"github.com/goodspb/repobento/internal/project"
)

func TestApplyOverrides(t *testing.T) {
	home := "/home/u"
	in := []project.Project{
		{Name: "vocab-api", Path: "/home/u/work/vocab-api", Summary: "extracted"},
		{Name: "dup", Path: "/home/u/code/dup", Summary: "first"},
		{Name: "dup", Path: "/home/u/other/dup", Summary: "second"},
		{Name: "plain", Path: "/home/u/plain", Summary: "untouched"},
	}
	orig := append([]project.Project(nil), in...)
	overrides := map[string]Override{
		"vocab-api":  {Summary: "  Manual\n summary  ", Tags: []string{"active"}},
		"~/code/dup": {Tags: []string{"pinned"}}, // path key beats name key
		"dup":        {Summary: "by name"},       // applies to the other dup only
		"ghost":      {Summary: "matches nothing"},
		"/abs/none":  {Summary: "matches nothing either"},
	}

	got, unmatched := ApplyOverrides(in, overrides, home)
	want := []project.Project{
		{Name: "vocab-api", Path: "/home/u/work/vocab-api", Summary: "Manual summary", Tags: []string{"active"}},
		{Name: "dup", Path: "/home/u/code/dup", Summary: "first", Tags: []string{"pinned"}},
		{Name: "dup", Path: "/home/u/other/dup", Summary: "by name"},
		{Name: "plain", Path: "/home/u/plain", Summary: "untouched"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if !reflect.DeepEqual(unmatched, []string{"/abs/none", "ghost"}) {
		t.Errorf("unmatched = %v", unmatched)
	}
	if !reflect.DeepEqual(in, orig) {
		t.Error("input slice was mutated")
	}
}

func TestApplyOverridesTagsAreCopied(t *testing.T) {
	ov := map[string]Override{"a": {Tags: []string{"x"}}}
	got, _ := ApplyOverrides([]project.Project{{Name: "a", Path: "/a"}}, ov, "/h")
	got[0].Tags[0] = "changed"
	if ov["a"].Tags[0] != "x" {
		t.Error("override tags share backing array with result")
	}
}
