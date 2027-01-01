package migrate

import (
	"fmt"
	"maps"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migration"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// TRANSLATION 8 (plans/findings-fold.md §III.B8): an archived act that changes nothing the gap it answers
// is about is written answering none, and an edit answering none whose reason names a gap whose subject
// it changes is written answering that gap. The manifest states each, and the migrated record holds it:
// the edit, with the answer it carries, at its place.
//
// TRANSLATION 9 (lead call 2026-11-28): an archived mint whose check kind demands evidence no citation or
// computation can place as the answer to a gap on its subject takes check kind document, by the live
// mint's own predicate. Exactly four mints hold one. With them, the dropped answers leave no gap closed
// by its raiser with its live-answer demand unmet, a state the live close refuses.
func TestAnArchivedAnswerIsWrittenOnlyWhereItsActChangesTheSubject(t *testing.T) {
	type answering interface{ GetAnswers() string }
	dropped, linked, documents := map[string]int{}, map[string]string{}, map[string]string{}
	held := 0
	for _, name := range archivedRuns(t) {
		src, dir := recordtest.RequireArchive(t, name), recordtest.TmpRun(t)
		man, err := Migrate(src, dir, Entries(), Options{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if man.UnchangedAnswers == nil || man.ReasonAnswers == nil || man.DocumentChecks == nil {
			t.Errorf("%s: the manifest states no list of unchanged or reason answers, or of document checks", name)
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
		documentChecks(t, name, dir, man, documents)
	}
	total := 0
	for _, n := range dropped {
		total += n
	}
	if total != 857 || held != 1009 { // 428 the check admits, 22 by its span rules less m26 #192, the 7 linked, and 2026-12-15_report-doctree-doclang's 26, the great-wall pair's 233, 2026-12-26_report-doclang-tree's 150, and 2026-12-30_auditing-constitutions's 144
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
	want = map[string]string{
		"2026-10-11_is-91-prime-m20.tar.gz G-7a8dce54":              "computation",
		"2026-10-27_is-91-prime-m35.tar.gz G-71b829f4":              "computation",
		"bundle-store/2026-10-31_is-91-prime-m37.tar.gz G-f48cf70c": "computation",
		"bundle-store/2026-10-31_is-91-prime-m37.tar.gz G-55eb14f9": "source",
	}
	if !maps.Equal(documents, want) {
		t.Errorf("the mints written with check kind document = %v, want %v", documents, want)
	}
}

// documentChecks adds the mints the manifest of the named run, migrated into dir, says were written with
// check kind document to got, each read back off the record, and fails on a gap an answer was dropped
// from that its raiser closed with its demand unmet.
func documentChecks(t *testing.T, name, dir string, man *migration.Manifest, got map[string]string) {
	t.Helper()
	run := runtest.Open(t, dir)
	fam, err := record.FamilyOf(run)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range man.DocumentChecks {
		got[name+" "+c.Gap] = c.Was
		if g := fam.Gap(c.Gap); g == nil || g.Mint.GetCheckKind() != recordpb.CheckKind_CHECK_KIND_DOCUMENT {
			t.Errorf("%s: %s is not on the record with check kind document", name, c.Gap)
		}
	}
	unchanged, read := map[int64]bool{}, 0
	for _, id := range man.UnchangedAnswers {
		unchanged[id] = true
	}
	amended := map[string]string{} // an amended successor -> the gap it restated, whose id its acts are keyed on
	for _, l := range man.SupersedeLinks {
		if l.Outcome == linkAmended {
			amended[l.Successor] = l.Ancestor
		}
	}
	for _, e := range sourceEvents(t, name) {
		if !unchanged[e.ID] {
			continue
		}
		g, _ := e.Fields["answers"].(string)
		if to, ok := man.IDs[g]; ok {
			g = to
		}
		for to, ok := amended[g]; ok; to, ok = amended[g] {
			g = to
		}
		gap := fam.Gap(g)
		if gap == nil {
			t.Errorf("%s: the answer dropped from %d names %q, no gap of the migrated record", name, e.ID, g)
			continue
		}
		read++
		d, err := record.EvidenceDemandOf(run, g)
		if err != nil {
			t.Fatal(err)
		}
		if !gap.Open && !gap.ClosedByBench && d.Unmet() {
			t.Errorf("%s: %s is closed by its raiser with its %s demand unmet, and the answer of %d was dropped", name, g, d.CheckKind, e.ID)
		}
	}
	if read != len(unchanged) {
		t.Errorf("%s: %d of %d dropped answers were read off the source", name, read, len(unchanged))
	}
}
