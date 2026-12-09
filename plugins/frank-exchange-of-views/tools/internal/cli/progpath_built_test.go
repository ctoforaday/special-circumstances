package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"
	"github.com/ctoforaday/special-circumstances/shared/buildid"
	"github.com/ctoforaday/special-circumstances/shared/progpath"
)

// A REMEDY THE BUILT feov-record PRINTS NAMES ITS SIBLING BY THE PATH BESIDE IT. In-process, progpath
// names every program in its fixed test directory, so only a real build at a real path shows the
// wiring resolves to the folder the running binary is in: the legacy-shard refusal names
// feov-migrate there.
func TestTheBuiltRecordToolNamesItsSiblingByPath(t *testing.T) {
	bin := testbuild.Binary(t, "feov-record")
	dir, err := filepath.EvalSymlinks(filepath.Dir(bin))
	if err != nil {
		t.Fatal(err)
	}
	run := t.TempDir()
	records := filepath.Join(run, "records")
	if err := os.MkdirAll(records, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(records, "events-blue-synthesize-864c76fd.jsonl"), []byte(`{"seq":1,"type":"register"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := execRecord(bin, nil, "graph", "--run", run, "--seat-id", "operator")
	if err == nil {
		t.Fatalf("a run holding a legacy shard was read:\n%s", out)
	}
	migrate := progpath.Word(filepath.Join(dir, buildid.ExeName("feov-migrate")))
	if want := "`" + migrate + " --from <runDir> --to <freshDir>`"; !strings.Contains(out, want) {
		t.Errorf("the refusal does not name %q:\n%s", want, out)
	}
}
