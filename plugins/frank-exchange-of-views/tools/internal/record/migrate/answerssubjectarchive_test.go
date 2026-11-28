package migrate

import (
	"fmt"
	"maps"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// TRANSLATION 8 (plans/findings-fold.md §III.B8): an archived act that changes nothing the gap it answers
// is about is written answering none, and an edit answering none whose reason names a gap whose subject
// it changes is written answering that gap. The manifest states each, and the migrated record holds it:
// the edit, with the answer it carries, at its place.
func TestAnArchivedAnswerIsWrittenOnlyWhereItsActChangesTheSubject(t *testing.T) {
	type answering interface{ GetAnswers() string }
	dropped, linked := map[string]int{}, map[string]string{}
	held := 0
	for _, name := range archivedRuns(t) {
		src, dir := recordtest.RequireArchive(t, name), recordtest.TmpRun(t)
		man, err := Migrate(src, dir, Entries(), Options{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if man.UnchangedAnswers == nil || man.ReasonAnswers == nil {
			t.Errorf("%s: the manifest states no list of unchanged or reason answers", name)
		}
		if n := len(man.UnchangedAnswers); n > 0 {
			dropped[name] = n
		}
		answered := map[string]int{} // the gaps the migrated edits answer, whose reason names them
		m, err := record.MergedEvents(runtest.Open(t, dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range m.Events {
			switch e.GetType() {
			case recordpb.EventType_EVENT_TYPE_BLUE_EDIT, recordpb.EventType_EVENT_TYPE_RETIRE,
				recordpb.EventType_EVENT_TYPE_CITE, recordpb.EventType_EVENT_TYPE_COMPUTATION:
				body, ok := recordpb.Body(e)
				if !ok {
					t.Fatalf("%s: a %s holds no body", name, recordpb.Word(e.GetType()))
				}
				if a := body.(answering).GetAnswers(); a != "" {
					held++
					answered[a]++
				}
			}
		}
		for _, r := range man.ReasonAnswers {
			linked[fmt.Sprintf("%s %d", name, r.OldID)] = r.Gap
			if answered[r.Gap] == 0 {
				t.Errorf("%s: the manifest links edit %d to %s, and no migrated act answers it", name, r.OldID, r.Gap)
			}
		}
	}
	total := 0
	for _, n := range dropped {
		total += n
	}
	if total != 835 || held != 456 { // 428 the check admits, 22 by its span rules less m26 #192, and the 7 linked
		t.Errorf("answers dropped %d, held %d by archive %v", total, held, dropped)
	}
	// gblock's ruling, 2026-11-28: these seven, and no other, are linked.
	want := map[string]string{
		"2026-10-09_is-91-prime-wave-a.tar.gz 399":               "G-cb248920",
		"2026-10-18_is-91-prime-m29.tar.gz 219":                  "G-bde527eb",
		"2026-10-18_is-91-prime-m29.tar.gz 460":                  "G-c55e607d",
		"2026-11-10_auditing-constitutions-gap-audit.tar.gz 387": "G-b258fbf8",
		"2026-11-10_auditing-constitutions-gap-audit.tar.gz 390": "G-078d4e91",
		"2026-11-12_is-91-prime-1838.tar.gz 452":                 "G-530b345f",
		"bundle-store/2026-11-04_is-91-prime-m38.tar.gz 680":     "G-520ab5e7",
	}
	if !maps.Equal(linked, want) {
		t.Errorf("edits linked to the gap their reason names = %v, want %v", linked, want)
	}
}
