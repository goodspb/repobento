package extract

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCleanInline(t *testing.T) {
	cases := []struct{ in, want string }{
		{"[![CI](https://x/badge.svg)](https://x) Fast tool", "Fast tool"},
		{"![logo](a.png) hello", "hello"},
		{"![logo][ref] hello", "hello"},
		{"see [docs](https://d) and [ref][1]", "see docs and ref"},
		{"**bold** _keep_under_ `code` ~~gone~~ *em*", "bold _keep_under_ code gone em"},
		{"<b>Tom</b> &amp; Jerry&nbsp;x", "Tom & Jerry x"},
		{"  lots \n of   space ", "lots of space"},
	}
	for _, c := range cases {
		if got := cleanInline(c.in); got != c.want {
			t.Errorf("cleanInline(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestParagraphs(t *testing.T) {
	doc := strings.Join([]string{
		"---", "title: x", "---",
		"<!-- multi", "line comment -->",
		"<h1 align=center>Title</h1>",
		"Setext Heading",
		"==============",
		"<p><img src=x></p>",
		"",
		"> Quoted intro",
		"> continues.",
		"",
		"```go",
		"not prose",
		"```",
		"| a | b |",
		"- item one",
		"- item two",
		"***",
		"..  image:: x.png",
		"Last line\r",
	}, "\n")
	want := []string{"Quoted intro continues.", "item one item two", "Last line"}
	if got := paragraphs(doc); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestParagraphsUnterminatedFrontMatter(t *testing.T) {
	got := paragraphs("---\nonly text")
	if !reflect.DeepEqual(got, []string{"only text"}) {
		t.Errorf("got %q", got)
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("short", 10); got != "short" {
		t.Errorf("got %q", got)
	}
	long := strings.Repeat("word ", 60)
	got := truncate(long, 50)
	if utf8.RuneCountInString(got) > 50 || !strings.HasSuffix(got, "word…") {
		t.Errorf("word-boundary truncate gave %q", got)
	}
	cjk := strings.Repeat("项目", 150)
	got = truncate(cjk, 200)
	if n := utf8.RuneCountInString(got); n != 200 || !strings.HasSuffix(got, "…") {
		t.Errorf("cjk truncate: %d runes, %q", n, got[len(got)-6:])
	}
}

func TestParagraphsSkipsNavigationLists(t *testing.T) {
	doc := "## Table of Contents\n\n- [Intro](#intro)\n  - [Sub](#sub)\n1. [Usage](#usage)\n\n" +
		"- See [docs](https://d) for more\n\nReal description."
	want := []string{"See docs for more", "Real description."}
	if got := paragraphs(doc); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}
