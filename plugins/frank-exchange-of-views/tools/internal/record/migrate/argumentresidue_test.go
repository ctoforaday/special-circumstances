package migrate_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migrate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// argumentResidue is, per archived run, the closings and positions migrate writes as no event — the
// arguments the write path refuses (record.ClosingRefusal, record.PositionRefusal) — with what the
// migrated record then says of the closing and position duties. It is the residue stated with epoch
// 38 (gblock, 2026-10-23: "Drop all, stated"); run-archive/ holds every dropped argument byte for
// byte.
//
// THE DUTIES ARE THE ONES THE RECORD SAID BEFORE THE DROP. A dropped closing is the chair's, or
// blue's on a gap no unruled docket motion stood on, and a dropped position is no chair's, so none of
// them discharged a duty: a tally that moves here means the drop took an argument a duty read. The
// exceptions are Translations 3 and 4's (EventSchema 86): a docket no dispatch filed, an opinion, and a
// dispatch's docket left on a superseded gap are written as no event, so no closing is owed on them
// and their closings are refused with them; a docketing a Close ended owes nothing after it, so the
// closings filed after the close are refused (no docketing stands); and red's closing on a docketing
// whose question takes text, with no road, is refused (requireClosingStatement), leaving the lens's
// duty missing where its docketing was ruled or stands. m29's three docketings and m30's one stand on
// gaps whose supersede link Translation 7 drops or amends, so blue's closings on them come forward and
// the lens's, refused, leave its duty missing.
var argumentResidue = map[string]struct {
	closings, positions int
	duties, sittings    string
}{
	"2026-08-22_is-7-prime":                       {2, 1, "", "not_owed=2"},
	"2026-08-22_is-7-prime-run2":                  {0, 2, "", "not_owed=2"},
	"2026-08-22_record-store-authority":           {5, 6, "", "not_owed=2"},
	"2026-08-22_sqlite-schema-source":             {4, 3, "", "not_owed=2"},
	"2026-08-23_research-loop-counterparts":       {0, 7, "", "not_owed=4"},
	"2026-08-23_sleeper-service-plan":             {20, 9, "", "not_owed=4"},
	"2026-09-02_quadratic-formula":                {19, 10, "", "not_owed=5"},
	"2026-09-09_is-91-prime-a":                    {1, 5, "", "not_owed=5"},
	"2026-09-09_is-91-prime-b":                    {0, 2, "", "not_owed=1"},
	"2026-09-10_is-91-prime-b3":                   {0, 6, "", "not_owed=1"},
	"2026-09-11_is-91-prime-b4":                   {0, 4, "", "not_owed=1"},
	"2026-09-11_is-91-prime-b5":                   {0, 7, "", "not_owed=1"},
	"2026-09-11_is-91-prime-b6":                   {2, 5, "", "not_owed=1"},
	"2026-09-11_is-91-prime-b7":                   {0, 5, "", "not_owed=5"},
	"2026-09-11_is-91-prime-b8":                   {0, 3, "", "not_owed=4"},
	"2026-09-11_is-91-prime-b9":                   {0, 7, "", "not_owed=6"},
	"2026-10-09_is-91-prime-wave-a":               {0, 5, "", "not_owed=6"},
	"2026-10-10_is-91-prime-m19":                  {0, 8, "", "not_owed=10"},
	"2026-10-11_is-91-prime-m20":                  {0, 2, "", "not_owed=7"},
	"2026-10-12_is-91-prime-wave-b":               {6, 6, "", "not_owed=9"},
	"2026-10-13_is-91-prime-m23":                  {0, 5, "", "not_owed=8"},
	"2026-10-17_is-91-prime-07d":                  {1, 2, "", "not_owed=5"},
	"2026-10-17_is-91-prime-final":                {0, 0, "", "not_owed=2"},
	"2026-10-17_is-91-prime-m26":                  {0, 3, "", "not_owed=8"},
	"2026-10-17_is-91-prime-m27":                  {0, 5, "", "not_owed=10"},
	"2026-10-18_is-91-prime-m28":                  {3, 8, "blue:not_owed=2,lens:not_owed=2", "not_owed=12"},
	"2026-10-18_is-91-prime-m29":                  {4, 6, "blue:awaited=1,blue:filed=3,lens:missing=4", "not_owed=9"},
	"2026-10-18_is-91-prime-n1":                   {0, 0, "", "not_owed=2"},
	"2026-10-19_is-91-prime-m30":                  {1, 3, "blue:filed=1,lens:missing=1", "not_owed=7"},
	"2026-10-24_is-91-prime-m32":                  {2, 0, "blue:not_owed=1,lens:not_owed=1", "filed=1,not_owed=6"},
	"2026-10-24_is-91-prime-1565":                 {6, 0, "blue:filed=2,blue:not_owed=3,lens:not_owed=5", "not_owed=12"},
	"2026-10-27_is-91-prime-m35":                  {8, 0, "blue:filed=4,blue:not_owed=2,lens:filed=1,lens:missing=2,lens:not_owed=3", "not_owed=6"},
	"2026-10-29_is-91-prime-m36":                  {0, 0, "", "not_owed=8"},
	"2026-10-30_mersenne-31-prime-sum":            {10, 0, "blue:not_owed=1,lens:not_owed=1", "not_owed=12"},
	"2026-11-04_eiffel-tower-height":              {4, 0, "blue:filed=2,lens:missing=2", "not_owed=12"},
	"2026-11-11_eiffel-tower-height":              {1, 0, "blue:filed=1,lens:missing=1", "not_owed=12"},
	"2026-11-12_is-91-prime-1838":                 {0, 0, "", "not_owed=10"},
	"2026-11-14_is-91-prime-1883":                 {2, 0, "", "not_owed=9"},
	"2026-11-10_auditing-constitutions-gap-audit": {0, 0, "", "not_owed=12"},
	"2026-12-15_report-doctree-doclang":           {0, 0, "", "not_owed=5"},
	// m37's and m38's duties are stated as the migrated fold reads them, which this binary can read and
	// their native records it cannot. m37's six closings written as no event, and its duties, are the
	// findings fold's Translations 3, 4 and 7 on its docketings (its rulings 744, 745, 971, 1196 and
	// 1197 written as no event): the exceptions above, measured identically with the fold alone.
	"bundle-store/2026-10-31_is-91-prime-m37": {6, 0, "blue:filed=1,blue:not_owed=5,lens:filed=1,lens:missing=1,lens:not_owed=4", "not_owed=12"},
	"bundle-store/2026-11-04_is-91-prime-m38": {0, 0, "blue:awaited=1,blue:filed=1,lens:awaited=1,lens:filed=1", "not_owed=12"},
	"2026-12-09_great-wall-leo-visibility":    {0, 0, "blue:filed=1,lens:filed=1", "not_owed=12"},
	"2026-12-17_great-wall-leo":               {0, 0, "blue:not_owed=2,lens:not_owed=2", "not_owed=12"},
	"2026-12-26_report-doclang-tree":          {0, 0, "", "not_owed=10"},
	"2026-12-30_auditing-constitutions":       {0, 0, "blue:filed=1,lens:filed=3", "not_owed=12"},
}

// EVERY ARCHIVED RUN'S REFUSED ARGUMENTS ARE WRITTEN AS NO EVENT, AND ONLY THEY. Per run, the
// manifest's events_in less its events_out for closing and position is the residue above; every
// closing the migrated record holds is a party's, and every position the chair's; and the closing
// and position duties read as they did before the drop.
func TestEveryArchivedRunDropsOnlyTheArgumentsTheWriteRefuses(t *testing.T) {
	tarballs := migrate.ArchivedRuns(t)
	seen := map[string]bool{}
	for _, tb := range tarballs {
		name := strings.TrimSuffix(tb, ".tar.gz")
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			want, stated := argumentResidue[name]
			if !stated {
				t.Fatalf("%s is archived and its residue is not stated in argumentResidue", name)
			}
			res, run := migrateArchive(t, name+".tar.gz")
			fam, err := record.FamilyOf(run)
			if err != nil {
				t.Fatal(err)
			}
			// A LOST ACT MOVES THE DUTIES ON ITS GAP, AND ONLY THERE. A bench ruling lost for want of
			// a delivery leaves its docket motion unruled, so the docketing never ends: a closing
			// filed after the archived ruling answers it (the write accepts it, so it is written
			// rather than dropped), a party's later sitting reads it missing, and a later close or
			// supersession reads it not owed. A lost close takes the closing act that made a duty not
			// owed. touched is each gap a lost close closed or a lost ruling's motion docketed.
			touched := migrate.LostCloseGaps(t, name+".tar.gz", res)
			lostRulings := migrate.LostRulingMotions(t, name+".tar.gz", res)
			for _, e := range fam.Events {
				if m, ok := recordpb.BodyAs[*recordpb.Motion](e); ok && lostRulings[m.GetMotionId()] && m.GetDocket().GetGapId() != "" {
					touched[m.GetDocket().GetGapId()] = true
				}
			}
			closings := res.In["closing"] - res.Out["closing"]
			positions := res.In["position"] - res.Out["position"]
			reaccepted := 0
			for _, e := range fam.Events {
				if c, ok := recordpb.BodyAs[*recordpb.Closing](e); ok && touched[c.GetGapId()] {
					reaccepted++
				}
			}
			if positions != want.positions || closings > want.closings || want.closings-closings > reaccepted {
				t.Errorf("migrate wrote %d closing(s) and %d position(s) as no event, want %d and %d, less at most the %d closing(s) written on a gap whose ruling or close is lost",
					closings, positions, want.closings, want.positions, reaccepted)
			}
			minter := map[string]string{}
			for _, e := range fam.Events {
				if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
					minter[m.GetGapId()] = e.GetSeatId()
				}
			}
			author := record.AuthorsOn(fam.Events)
			for _, e := range fam.Events {
				if c, ok := recordpb.BodyAs[*recordpb.Closing](e); ok && !record.IsClosingParty(e.GetSeatId(), minter[c.GetGapId()], author(c.GetGapId())) {
					t.Errorf("the migrated record holds %s's closing on %s, minted by %s — no party's", e.GetSeatId(), c.GetGapId(), minter[c.GetGapId()])
				}
				if _, ok := recordpb.BodyAs[*recordpb.Position](e); ok && record.PositionRefusal(e.GetSeatId()) != nil {
					t.Errorf("the migrated record holds a position from %s, which is not the chair", e.GetSeatId())
				}
			}
			duties, moved := map[string]int{}, map[string]int{}
			closingDuties, err := record.ClosingDuties(run)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range closingDuties {
				party := "lens"
				if d.Party == "blue-respond" {
					party = "blue"
				}
				if touched[d.GapID] {
					moved[party]++
					continue
				}
				duties[party+":"+string(d.State)]++
			}
			sittings := map[string]int{}
			for _, s := range record.PositionSittings(fam.Events, fam.At, record.AfterTheRun) {
				sittings[string(s.State)]++
			}
			// A duty on no touched gap reads as stated; the stated tally less those is the touched
			// duties' share, which must hold exactly as many duties per party as the fold now reads
			// on touched gaps. A duty that moves on an untouched gap breaks the first.
			if len(moved) == 0 {
				if got := tally(duties); got != want.duties {
					t.Errorf("closing duties read %q, want %q", got, want.duties)
				}
			} else {
				rest := parseTally(t, want.duties)
				for k, n := range duties {
					if rest[k] -= n; rest[k] < 0 {
						t.Errorf("closing duties on gaps no lost act names read %q, more %s than the stated %q", tally(duties), k, want.duties)
					}
				}
				share := map[string]int{}
				for k, n := range rest {
					share[strings.SplitN(k, ":", 2)[0]] += n
				}
				if tally(share) != tally(moved) {
					t.Errorf("the stated duties %q less those on untouched gaps %q leave %v per party; the fold reads %v on gaps a lost act names", want.duties, tally(duties), share, moved)
				}
			}
			if got := tally(sittings); got != want.sittings {
				t.Errorf("chair sittings' positions read %q, want %q", got, want.sittings)
			}
		})
	}
	for name := range argumentResidue {
		if !seen[name] {
			t.Errorf("argumentResidue states %s, which is not archived", name)
		}
	}
}

// tally renders counts as "k=n,…" in key order.
func tally(m map[string]int) string {
	var parts []string
	for k, n := range m {
		parts = append(parts, fmt.Sprintf("%s=%d", k, n))
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}

// parseTally reads tally's "k=n,…" back into counts.
func parseTally(t *testing.T, s string) map[string]int {
	t.Helper()
	out := map[string]int{}
	if s == "" {
		return out
	}
	for _, kv := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(kv, "=")
		n, err := strconv.Atoi(v)
		if !ok || err != nil {
			t.Fatalf("stated tally %q does not read: %q", s, kv)
		}
		out[k] = n
	}
	return out
}
