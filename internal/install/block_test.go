package install

import (
	"errors"
	"strings"
	"testing"
)

const body = "See ~/.repobento/projects.md."

func block(b string) string { return BeginMarker + "\n" + b + "\n" + EndMarker }

func TestUpsertAppends(t *testing.T) {
	cases := map[string]string{
		"":           block(body) + "\n",
		"abc":        "abc\n" + block(body) + "\n",
		"abc\n":      "abc\n\n" + block(body) + "\n",
		"abc\n\n":    "abc\n\n\n" + block(body) + "\n",
		"# T\n\nx\n": "# T\n\nx\n\n" + block(body) + "\n",
	}
	for in, want := range cases {
		got, err := Upsert(in, body+"\n\n")
		if err != nil || got != want {
			t.Errorf("Upsert(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestUpsertIsIdempotentAndReplacesInPlace(t *testing.T) {
	doc := "before\n\n" + block("old body\nline two") + "\nafter\n"
	once, err := Upsert(doc, body)
	if err != nil {
		t.Fatal(err)
	}
	want := "before\n\n" + block(body) + "\nafter\n"
	if once != want {
		t.Errorf("replace:\n got %q\nwant %q", once, want)
	}
	twice, _ := Upsert(once, body)
	if twice != once {
		t.Errorf("second upsert changed the document:\n%q\n%q", once, twice)
	}
}

func TestRemoveRestoresOriginal(t *testing.T) {
	for _, orig := range []string{"", "abc", "abc\n", "abc\n\n", "# T\n\nx\n", "no newline\nat end"} {
		installed, err := Upsert(orig, body)
		if err != nil {
			t.Fatal(err)
		}
		again, _ := Upsert(installed, body)
		got, found, err := Remove(again)
		if err != nil || !found || got != orig {
			t.Errorf("round trip of %q: got %q found=%v err=%v", orig, got, found, err)
		}
	}
}

func TestRemoveMiddleBlock(t *testing.T) {
	doc := "top\n\n" + block(body) + "\n\nbottom\n"
	got, found, err := Remove(doc)
	if err != nil || !found || got != "top\n\nbottom\n" {
		t.Errorf("got %q found=%v err=%v", got, found, err)
	}
	if got, found, _ := Remove("nothing here\n"); found || got != "nothing here\n" {
		t.Errorf("no block: %q %v", got, found)
	}
}

func TestMalformedMarkers(t *testing.T) {
	docs := []string{
		BeginMarker + "\nno end\n",
		"no begin\n" + EndMarker + "\n",
		EndMarker + "\n" + BeginMarker + "\n",
		block("a") + "\n" + block("b") + "\n",
	}
	for _, d := range docs {
		if _, err := Upsert(d, body); !errors.Is(err, ErrMalformed) {
			t.Errorf("Upsert(%q): want ErrMalformed, got %v", d, err)
		}
		if _, _, err := Remove(d); !errors.Is(err, ErrMalformed) {
			t.Errorf("Remove(%q): want ErrMalformed, got %v", d, err)
		}
	}
}

func TestMarkersMustBeWholeLines(t *testing.T) {
	// A marker quoted inside prose is not a block boundary.
	doc := "Docs mention `" + BeginMarker + "` inline.\n"
	got, err := Upsert(doc, body)
	if err != nil || !strings.HasSuffix(got, block(body)+"\n") {
		t.Errorf("got %q, %v", got, err)
	}
	// Trailing whitespace or CR on a marker line is tolerated.
	crlf := "x\r\n" + BeginMarker + " \r\nold\r\n" + EndMarker + "\r\n"
	if _, found, err := Remove(crlf); err != nil || !found {
		t.Errorf("CRLF block: found=%v err=%v", found, err)
	}
}

func TestBlockBody(t *testing.T) {
	doc, _ := Upsert("", "line1\nline2")
	if got, ok := BlockBody(doc); !ok || got != "line1\nline2" {
		t.Errorf("BlockBody = %q, %v", got, ok)
	}
	if _, ok := BlockBody("plain"); ok {
		t.Error("no block should report false")
	}
}
