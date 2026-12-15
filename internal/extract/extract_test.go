package extract

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/goodspb/repobento/internal/testutil"
)

func TestProjectFixture(t *testing.T) {
	ws := testutil.CopyFixture(t, "workspace")
	got := Project(filepath.Join(ws, "alpha-go"))
	if got.Name != "alpha-go" || got.Path != filepath.Join(ws, "alpha-go") {
		t.Errorf("name/path: %+v", got)
	}
	if got.Remote != "https://github.com/goodspb/alpha-go.git" {
		t.Errorf("remote not sanitized: %q", got.Remote)
	}
	if !reflect.DeepEqual(got.Stack, []string{"Go"}) || got.HasAgentDocs {
		t.Errorf("stack/agent docs: %+v", got)
	}

	empty := Project(filepath.Join(ws, "empty-repo"))
	if empty.Stack == nil || len(empty.Stack) != 0 || empty.LastCommit != "" {
		t.Errorf("empty repo: %+v", empty)
	}
}

func TestAllPreservesOrder(t *testing.T) {
	ws := testutil.CopyFixture(t, "workspace")
	dirs := []string{
		filepath.Join(ws, "delta-rust"),
		filepath.Join(ws, "alpha-go"),
		filepath.Join(ws, "group/beta-web"),
	}
	got := All(dirs, 2)
	names := []string{got[0].Name, got[1].Name, got[2].Name}
	if !reflect.DeepEqual(names, []string{"delta-rust", "alpha-go", "beta-web"}) {
		t.Errorf("order: %v", names)
	}
	if !got[0].HasAgentDocs || !got[2].HasAgentDocs {
		t.Error("agent docs not detected")
	}
	if len(All(nil, 0)) != 0 {
		t.Error("empty input")
	}
}
