package scanner

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func TestCandidates(t *testing.T) {
	home := t.TempDir()
	testutil.MakeRepo(t, home, "code/a")
	testutil.MakeRepo(t, home, "code/b")
	testutil.MakeRepo(t, home, "work/c")
	testutil.MakeRepo(t, home, "aaa/d")
	testutil.MakeRepo(t, home, "Library/Mobile Documents/repo")
	testutil.MakeRepo(t, home, ".config/repo")
	testutil.MakeRepo(t, home, "deep/1/2/3/4/too-deep")
	testutil.WriteFile(t, home, "empty/readme.txt", "x")

	got, err := Candidates(home, 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []Candidate{
		{Path: filepath.Join(home, "code"), Repos: 2},
		{Path: filepath.Join(home, "aaa"), Repos: 1},
		{Path: filepath.Join(home, "work"), Repos: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}

	if _, err := Candidates(filepath.Join(home, "missing"), 4); err == nil {
		t.Error("expected error for missing home")
	}
}
