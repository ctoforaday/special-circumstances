package migrate_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migration"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// docketCensus is every archive Translations 3 and 4 read: the committed set, bundle-store/'s m37
// (six impasse dockets) and m38 (two bench regrades) among them.
func docketCensus(t *testing.T) []string {
	t.Helper()
	return archiveTarballs(t)
}

// archivedDocketing is one docketing of a migrated run, as the test reads it.
type archivedDocketing struct {
	gap, cause string
	standing   bool
	ruling     *recordpb.DocketRuling
}

// docketingsOfMigrated is the migrated run's docketings in record order, and its docket rulings.
func docketingsOfMigrated(t *testing.T, name string) (*migration.Manifest, []archivedDocketing, []*recordpb.MotionRule, []*record.Event) {
	t.Helper()
	res, run := migrateArchive(t, name)
	merged, err := record.MergedEvents(run)
	if err != nil {
		t.Fatal(err)
	}
	var out []archivedDocketing
	for _, d := range record.DocketingsOf(merged.Events) {
		a := archivedDocketing{gap: d.GapID, cause: recordpb.Word(d.Cause), standing: d.Standing()}
		if d.Ruling != nil {
			a.ruling = d.Ruling.GetDocket()
		}
		out = append(out, a)
	}
	var rulings []*recordpb.MotionRule
	for _, e := range merged.Events {
		if r, ok := recordpb.BodyAs[*recordpb.MotionRule](e); ok && r.GetDocket() != nil {
			rulings = append(rulings, r)
		}
	}
	return res, out, rulings, merged.Events
}

// docketResidue is the stated residue a run's manifest carries, per list (migration.DocketResidue).
type docketResidue struct {
	opinions, party, ended, benchRegrades, spotChecks, inquiryChecks, restatedClosings []int64
}

// wantDocketResidue is the measured residue of Translations 3 and 4 per run (probe of 2026-11-22,
// recounted after R1's merge of main, plans/findings-fold.md §III.B8): the source ids each list
// names. A run absent states none. A close the delivered-text rule loses ends no docketing, so the
// ruling after it stands (m28 589, 659; m32 483; m35 582) or is lost with it (m29 576); a
// spot-check of a gap such a close left open is written as no event (is-91-prime-a 163, wave-b 626).
// m37's rulings 744 and 745 are of the docketings on G-8405d5e1 and G-584d152f, which the Amend
// Translation 7 writes for each one's supersede link ended first. No archived party filed a second
// closing on one docketing (record.RestatedClosingRefusal; measured 2026-12-03 over every archive: none).
var wantDocketResidue = map[string]docketResidue{
	"2026-08-22_is-7-prime-run2.tar.gz":            {opinions: []int64{149, 150, 151, 152, 153, 154, 155}},
	"2026-08-22_is-7-prime.tar.gz":                 {opinions: []int64{147, 148}},
	"2026-08-22_sqlite-schema-source.tar.gz":       {opinions: []int64{210, 211}},
	"2026-08-23_research-loop-counterparts.tar.gz": {opinions: []int64{529, 530, 531}},
	"2026-08-23_sleeper-service-plan.tar.gz": {opinions: []int64{296, 412, 413, 414, 415, 416, 514, 515, 518, 519},
		spotChecks: []int64{474}},
	"2026-09-02_quadratic-formula.tar.gz": {opinions: []int64{456, 457, 458, 459, 460, 461, 462, 463, 659, 660, 661, 662, 663, 664, 665, 741, 804},
		spotChecks: []int64{542, 710, 766}},
	"2026-09-09_is-91-prime-a.tar.gz":                {party: []int64{132, 160}, spotChecks: []int64{163}},
	"2026-09-10_is-91-prime-b3.tar.gz":               {party: []int64{150, 173}},
	"2026-09-11_is-91-prime-b6.tar.gz":               {party: []int64{179, 180, 186, 187}},
	"2026-10-12_is-91-prime-wave-b.tar.gz":           {party: []int64{325, 326, 431, 432, 489, 609, 615, 672}, spotChecks: []int64{626, 698}},
	"2026-10-17_is-91-prime-07d.tar.gz":              {party: []int64{372, 383}},
	"2026-10-24_is-91-prime-1565.tar.gz":             {ended: []int64{557, 558, 559, 560, 872}},
	"2026-10-27_is-91-prime-m35.tar.gz":              {party: []int64{404, 520, 584, 586}, ended: []int64{580, 581, 583}},
	"2026-10-30_mersenne-31-prime-sum.tar.gz":        {party: []int64{541, 542, 667, 668, 780, 836, 881, 882}, ended: []int64{792}},
	"2026-11-04_eiffel-tower-height.tar.gz":          {party: []int64{777, 885}},
	"2026-11-11_eiffel-tower-height.tar.gz":          {benchRegrades: []int64{669}},
	"2026-11-14_is-91-prime-1883.tar.gz":             {party: []int64{266, 459}, inquiryChecks: []int64{489}},
	"bundle-store/2026-10-31_is-91-prime-m37.tar.gz": {ended: []int64{744, 745, 971, 1196, 1197}},
	"bundle-store/2026-11-04_is-91-prime-m38.tar.gz": {benchRegrades: []int64{427, 718}},
}

// wantDocketings is each run's docketings, by gap in record order, with the cause the live rule
// gives each (grade movement, else impasse). m29's three impasse docketings, m30's and m37's first
// two stand on gaps a supersede link named: Translation 7 drops m29's links (a moved location) and
// amends m30's and m37's, so each gap keeps its id and its docketing comes forward.
var wantDocketings = map[string][]string{
	"2026-10-18_is-91-prime-m28.tar.gz":  {"G-1e4a7bb0 impasse", "G-3a2c77c1 impasse"},
	"2026-10-18_is-91-prime-m29.tar.gz":  {"G-bde527eb impasse", "G-c55e607d impasse", "G-237fed96 impasse", "G-6f6f47fb grade_movement"},
	"2026-10-19_is-91-prime-m30.tar.gz":  {"G-97b44713 impasse"},
	"2026-10-24_is-91-prime-1565.tar.gz": {"G-f94c09fa impasse", "G-960d94a9 impasse", "G-620d9a8f impasse", "G-fe192a8a impasse", "G-5a88e946 impasse"},
	"2026-10-24_is-91-prime-m32.tar.gz":  {"G-fbdd91f9 impasse"},
	"2026-10-27_is-91-prime-m35.tar.gz": {"G-91f0c8e6 impasse", "G-08b7972e impasse", "G-1f1ae21f impasse", "G-18a9b00c impasse",
		"G-af7292e8 impasse", "G-650ee728 impasse"},
	"2026-10-30_mersenne-31-prime-sum.tar.gz":        {"G-221322e1 impasse"},
	"2026-11-04_eiffel-tower-height.tar.gz":          {"G-72aab1f2 impasse", "G-42584956 impasse"},
	"2026-11-11_eiffel-tower-height.tar.gz":          {"G-6e7c400f impasse"},
	"bundle-store/2026-10-31_is-91-prime-m37.tar.gz": {"G-8405d5e1 impasse", "G-584d152f impasse", "G-c3f84f98 impasse", "G-deced912 impasse", "G-deced912 impasse", "G-37347c3c impasse"},
	"bundle-store/2026-11-04_is-91-prime-m38.tar.gz": {"G-845422d8 impasse", "G-ca807516 impasse"},
	"2026-12-09_great-wall-leo-visibility.tar.gz":    {"G-d00c430e impasse"},
	"2026-12-17_great-wall-leo.tar.gz":               {"G-b7387ead impasse", "G-92e331c8 impasse"},
	"2026-12-30_auditing-constitutions.tar.gz":       {"G-62d87d09 impasse", "G-17f818c8 impasse"},
}

// T-B26. AN ARCHIVED DOCKET BECOMES A DOCKETING (EventSchema 86, §III.B13 Translation 3). Every
// docket the dispatch filed (O3, structural) is a Docketing at its place; its ruling names that
// docketing and no motion; every other docket and its ruling are written as no event (O2), with the
// opinion era's pairs, and the
// spot-checks of a gap those drops left open, and the inquiry checks only such a gap holds wanting — each stated in the manifest. No migrated record holds a
// docket motion, and none is refused.
func TestAnArchivedDocketBecomesADocketing(t *testing.T) {
	total := map[string]int{}
	for _, name := range docketCensus(t) {
		res, ks, rulings, evs := docketingsOfMigrated(t, name)
		if len(res.Refusals) != 0 {
			t.Errorf("%s: %d refusal(s); the first: %+v", name, len(res.Refusals), res.Refusals[0])
		}
		want := wantDocketResidue[name]
		for _, l := range []struct {
			what      string
			got, want []int64
		}{
			{"opinions", res.Dockets.Opinions, want.opinions},
			{"party dockets", res.Dockets.PartyDockets, want.party},
			{"ended rulings", res.Dockets.EndedRulings, want.ended},
			{"bench regrades", res.Dockets.BenchRegrades, want.benchRegrades},
			{"spot-checks", res.Dockets.SpotChecks, want.spotChecks},
			{"inquiry checks", res.Dockets.InquiryChecks, want.inquiryChecks},
			{"restated closings", res.Dockets.RestatedClosings, want.restatedClosings},
		} {
			if l.got == nil {
				t.Errorf("%s: the manifest's %s list is null, not a stated list", name, l.what)
			}
			if !slices.Equal(l.got, l.want) && !(len(l.got) == 0 && len(l.want) == 0) {
				t.Errorf("%s: %s written as no event %v, want %v", name, l.what, l.got, l.want)
			}
			total[l.what] += len(l.got)
		}
		var got []string
		for _, k := range ks {
			got = append(got, k.gap+" "+k.cause)
		}
		if !slices.Equal(got, wantDocketings[name]) {
			t.Errorf("%s: docketings %v, want %v", name, got, wantDocketings[name])
		}
		total["docketings"] += len(ks)
		ids := map[string]bool{}
		for _, e := range evs {
			if k, ok := recordpb.BodyAs[*recordpb.Docketing](e); ok {
				ids[k.GetDocketingId()] = true
				if seatclass.RoleOfSeat(e.GetSeatId()) != "chair" {
					t.Errorf("%s: docketing %s is written by %s, want the chair's dispatch", name, k.GetDocketingId(), e.GetSeatId())
				}
			}
			if m, ok := recordpb.BodyAs[*recordpb.Motion](e); ok && m.GetDocket() != nil && m.GetAct() == nil {
				t.Errorf("%s: docket motion %s stores no act", name, m.GetMotionId())
			}
		}
		for _, r := range rulings {
			if r.GetMotionId() != "" || !ids[r.GetDocket().GetDocketingId()] {
				t.Errorf("%s: docket ruling names motion %q and docketing %q, want no motion and a docketing on the record", name, r.GetMotionId(), r.GetDocket().GetDocketingId())
			}
		}
		// m35 G-18a9b00c: the dark-side's own docket (ev 404) drops, so the dispatch's is its one
		// docketing, ended by its minter's close ev 517, and its ruling ev 583 drops.
		if name == "2026-10-27_is-91-prime-m35.tar.gz" {
			n := 0
			for _, k := range ks {
				if k.gap == "G-18a9b00c" {
					n++
					if k.standing || k.ruling != nil {
						t.Errorf("m35 G-18a9b00c: its docketing stands=%v, ruled=%v; want ended by its minter's close, unruled", k.standing, k.ruling != nil)
					}
				}
			}
			if n != 1 {
				t.Errorf("m35 G-18a9b00c: %d docketing(s), want 1", n)
			}
		}
	}
	t.Logf("written as no event: %v; docketings written: %d", total, total["docketings"])
	for what, want := range map[string]int{"opinions": 41, "party dockets": 34, "ended rulings": 14,
		"bench regrades": 3, "spot-checks": 7, "inquiry checks": 1, "restated closings": 0, "docketings": 36} {
		if total[what] != want {
			t.Errorf("census: %s %d, want %d", what, total[what], want)
		}
	}
}

// T-B31. AN ARCHIVED BENCH WORD TAKES ITS SIDE (EventSchema 86, §III.B14 Translation 4). Each
// docketing's cause is the live rule's, printed beside the archived basis's impasse: every one is
// impasse but m29 G-6f6f47fb, whose lens's regrade (ev 540) moved it past the grade-movement threshold
// (ruled 2026-11-22: the live cause stands). A kept closing word is a for-author answer with blue stating
// none; a remand stays a remand with neither side nor grades; no ruling sets moved_grades; no bench
// Regrade is on any migrated record; a docketing a Close ended reads closed by its minter; m35
// G-650ee728 stands unruled at the run's end, and so does m29 G-6f6f47fb: its raiser's close (ev 561)
// and, with it, its ruling (ev 576) are lost acts (the close stands on no delivered text; the ruling,
// on a grade-movement docketing, keeps or restores no grade).
func TestAnArchivedBenchWordTakesItsSide(t *testing.T) {
	type kept struct{ gap, answer string }
	wantKept := map[string][]kept{
		"2026-10-18_is-91-prime-m28.tar.gz":              {{"G-1e4a7bb0", "author not_a_defect"}, {"G-3a2c77c1", "author not_a_defect"}},
		"2026-10-18_is-91-prime-m29.tar.gz":              {{"G-bde527eb", "author not_a_defect"}, {"G-c55e607d", "author not_a_defect"}, {"G-237fed96", "author not_a_defect"}},
		"2026-10-19_is-91-prime-m30.tar.gz":              {{"G-97b44713", "author not_a_defect"}},
		"2026-10-24_is-91-prime-m32.tar.gz":              {{"G-fbdd91f9", "author not_a_defect"}},
		"2026-10-27_is-91-prime-m35.tar.gz":              {{"G-91f0c8e6", "remanded"}, {"G-1f1ae21f", "author not_a_defect"}},
		"2026-11-04_eiffel-tower-height.tar.gz":          {{"G-72aab1f2", "remanded"}, {"G-42584956", "author not_a_defect"}},
		"2026-11-11_eiffel-tower-height.tar.gz":          {{"G-6e7c400f", "remanded"}},
		"bundle-store/2026-10-31_is-91-prime-m37.tar.gz": {{"G-deced912", "remanded"}},
		"bundle-store/2026-11-04_is-91-prime-m38.tar.gz": {{"G-845422d8", "remanded"}, {"G-ca807516", "author not_a_defect"}},
		"2026-12-09_great-wall-leo-visibility.tar.gz":    {{"G-d00c430e", "remanded"}},
		"2026-12-30_auditing-constitutions.tar.gz":       {{"G-62d87d09", "remanded"}, {"G-17f818c8", "remanded"}},
	}
	for _, name := range docketCensus(t) {
		_, ks, _, evs := docketingsOfMigrated(t, name)
		run := runOf(t, name)
		fam, err := record.FamilyOf(run)
		if err != nil {
			t.Fatal(err)
		}
		var got []kept
		for _, k := range ks {
			t.Logf("%s %s: live cause %s, archived basis impasse", name, k.gap, k.cause)
			wantCause := "impasse"
			if name == "2026-10-18_is-91-prime-m29.tar.gz" && k.gap == "G-6f6f47fb" {
				wantCause = "grade_movement"
			}
			if k.cause != wantCause {
				t.Errorf("%s %s: cause %s, want %s", name, k.gap, k.cause, wantCause)
			}
			switch {
			case k.ruling != nil:
				r := k.ruling
				if r.MovedGrades != nil {
					t.Errorf("%s %s: a migrated ruling sets moved_grades", name, k.gap)
				}
				answer := recordpb.Word(r.GetDisposition())
				if r.SidedWith != nil {
					answer = fmt.Sprintf("%s %s", recordpb.Word(r.GetSidedWith()), answer)
				}
				got = append(got, kept{k.gap, answer})
			case k.standing:
				if !(name == "2026-10-27_is-91-prime-m35.tar.gz" && k.gap == "G-650ee728") && !(name == "2026-10-18_is-91-prime-m29.tar.gz" && k.gap == "G-6f6f47fb") {
					t.Errorf("%s %s: a docketing stands at the run's end", name, k.gap)
				}
			default:
				g := fam.Gap(k.gap)
				if g == nil || g.Open || g.ClosedByBench {
					t.Errorf("%s %s: its docketing ended unruled and the gap is not closed by its minter", name, k.gap)
				}
			}
		}
		if !slices.Equal(got, wantKept[name]) && !(len(got) == 0 && len(wantKept[name]) == 0) {
			t.Errorf("%s: kept rulings %v, want %v", name, got, wantKept[name])
		}
		for _, e := range evs {
			if _, ok := recordpb.BodyAs[*recordpb.Regrade](e); ok && seatclass.RoleOfSeat(e.GetSeatId()) == "bench" {
				t.Errorf("%s: a bench regrade is on the migrated record", name)
			}
		}
	}
}

// runOf is the migrated run of the named archive.
func runOf(t *testing.T, name string) record.Run {
	t.Helper()
	_, run := migrateArchive(t, name)
	return run
}

// NO ARCHIVED RUN HOLDS TWO DOCKETINGS STANDING AT ONCE ON ONE GAP (R9 finding 4, measured 2026-12-03:
// the 30 archived docket rulings migrate asks DocketingStands of replay identically whether it asks
// the docketing itself or its gap's newest standing docketing — 16 stand where written, and the 14
// that do not are wantDocketResidue's ended lists; the migrated records hold 15 docket rulings). The
// two questions part only where a gap holds two standing docketings, so each archived docketing is
// written with none standing on its gap.
func TestNoArchivedGapHoldsTwoStandingDocketings(t *testing.T) {
	rulings := 0
	for _, name := range docketCensus(t) {
		_, _, rs, evs := docketingsOfMigrated(t, name)
		rulings += len(rs)
		for i, e := range evs {
			k, ok := recordpb.BodyAs[*recordpb.Docketing](e)
			if !ok {
				continue
			}
			for _, d := range record.DocketingsOf(evs[:i]) {
				if d.GapID == k.GetGapId() && d.Standing() {
					t.Errorf("%s: docketing %s is written on %s while %s stands there", name, k.GetDocketingId(), d.GapID, d.ID)
				}
			}
		}
	}
	if rulings != 18 {
		t.Errorf("the migrated archives hold %d docket rulings, want the 18 measured", rulings)
	}
}
