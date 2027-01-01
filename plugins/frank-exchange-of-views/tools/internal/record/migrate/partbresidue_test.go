package migrate

import (
	"database/sql"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// migratedDB is the migrated record of the named archive, read only.
func migratedDB(t *testing.T, name string) (*sql.DB, string) {
	t.Helper()
	_, dir := MigratedArchive(t, name)
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "records", "record.db")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db, dir
}

// T-B43. EVERY SUPERSEDE LINK'S OUTCOME IS COUNTED (Translation 7, §III.B8): what each archive's links
// become, and how many amends carry a regrade, per run and in all. An amended successor's id is on no
// row of the migrated record that names a gap: each is its ancestor's.
func TestEverySupersedeLinksOutcomeIsCounted(t *testing.T) {
	total, perRun := map[string]int{}, map[string]string{}
	for _, name := range partBRuns(t) {
		man, _ := MigratedArchive(t, name)
		db, _ := migratedDB(t, name)
		n, regraded := map[string]int{}, 0
		for _, l := range man.SupersedeLinks {
			n[l.Outcome]++
			total[l.Outcome]++
			if l.Regraded {
				regraded++
				total["regraded"]++
			}
			if l.Outcome != linkAmended {
				continue
			}
			for _, ref := range gapColumns(t, db) {
				var rows int
				if err := db.QueryRow(fmt.Sprintf(`SELECT count(*) FROM %q WHERE %q = ?`, ref[0], ref[1]), l.Successor).Scan(&rows); err != nil {
					t.Fatal(err)
				}
				if rows != 0 {
					t.Errorf("%s: %d row(s) of %s.%s name the amended successor %s, not its ancestor %s", name, rows, ref[0], ref[1], l.Successor, l.Ancestor)
				}
			}
		}
		if n[linkAmended] > 0 {
			perRun[strings.TrimSuffix(name, ".tar.gz")] = fmt.Sprintf("%d amended, %d regraded", n[linkAmended], regraded)
		}
	}
	if len(perRun) == 0 || !maps.Equal(total, wantSupersedeOutcomes) {
		t.Errorf("supersede links by outcome %v, want %v", total, wantSupersedeOutcomes)
	}
	if !maps.Equal(perRun, wantAmendedLinks) {
		t.Errorf("amended links per run %v, want %v", perRun, wantAmendedLinks)
	}
}

// gapColumns is every table column of db named for a gap's id.
func gapColumns(t *testing.T, db *sql.DB) [][2]string {
	t.Helper()
	rows, err := db.Query(`SELECT m.name, c.name FROM sqlite_master m JOIN pragma_table_info(m.name) c
	  WHERE m.type = 'table' AND c.name IN ('gap_id', 'answers', 'gap', 'id', 'subject', 'value')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out [][2]string
	for rows.Next() {
		var c [2]string
		if err := rows.Scan(&c[0], &c[1]); err != nil {
			t.Fatal(err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(out) < 10 {
		t.Fatalf("%d column(s) name a gap: the read found no schema", len(out))
	}
	return out
}

// T-B43, residue (§III.B8): replay runs no one-gap rule and drops a link whose ancestor is closed, so a
// migrated record can hold an open gap of a class on a subject where a ruling tombstone of that class
// stands, the ruled gap's own successor included. Counted by run over every archive.
func TestGapsStandingUnderARulingTombstoneAreCounted(t *testing.T) {
	got, tombstones := map[string][]string{}, 0
	for _, name := range partBRuns(t) {
		db, _ := migratedDB(t, name)
		rows, err := db.Query(`SELECT o."gap_id", r."gap_id"
		  FROM "tombstone_standing" ts JOIN "mint" r ON r."gap_id" = ts."gap_id" AND ts."kind" = 'ruling'
		  LEFT JOIN (SELECT m.* FROM "mint" m JOIN "gap_state" g ON g."gap_id" = m."gap_id" WHERE g."open" = 1) o ON o."gap_id" <> r."gap_id" AND o."class" = r."class"
		   AND ((o."location" <> '' AND o."location" = r."location")
		     OR (coalesce(o."about_ref", '') <> '' AND o."about_kind" = r."about_kind" AND o."about_ref" = r."about_ref"))
		  ORDER BY 2, 1`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var open sql.NullString
			var ruled string
			if err := rows.Scan(&open, &ruled); err != nil {
				t.Fatal(err)
			}
			tombstones++
			if open.Valid {
				got[name] = append(got[name], open.String+" under "+ruled)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
	if tombstones == 0 {
		t.Fatal("no ruling tombstone stands at any run's end: the count read nothing")
	}
	if !maps.EqualFunc(got, wantUnderTombstone, slices.Equal) {
		t.Errorf("open gaps under a standing ruling tombstone of their class %v, want %v", got, wantUnderTombstone)
	}
}

// T-B13. THE RAISER'S REGRADES UNDER AN IMPASSE DOCKETING ARE KEPT (§III.B8 (2)): a live raiser's regrade
// of a docketed gap is refused, and replay, which judges no act, writes the archived ones. Counted by
// run, and with them (7): no act carries accepted and answers a gap under a standing docketing on it.
func TestArchivedRegradesUnderADocketingAreKept(t *testing.T) {
	got, accepted, docketings := map[string]int{}, 0, 0
	for _, name := range partBRuns(t) {
		_, dir := MigratedArchive(t, name)
		run, err := record.OpenRun(dir)
		if err != nil {
			t.Fatal(err)
		}
		merged, err := record.MergedEvents(run)
		if err != nil {
			t.Fatal(err)
		}
		standing := map[string]recordpb.DocketingCause{}
		for i, e := range merged.Events {
			body, _ := recordpb.Body(e)
			switch b := body.(type) {
			case *recordpb.Docketing:
				docketings++
			case *recordpb.Regrade:
				if standing[b.GetGapId()] == recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE && seatclass.RoleOfSeat(e.GetSeatId()) != "bench" {
					got[name]++
				}
			case *recordpb.BlueEdit:
				if b.GetAccepted() && standing[b.GetAnswers()] != 0 {
					accepted++
				}
			case *recordpb.Retire:
				if b.GetAccepted() && standing[b.GetAnswers()] != 0 {
					accepted++
				}
			}
			clear(standing)
			for _, d := range record.DocketingsOf(merged.Events[:i+1]) {
				if d.Standing() {
					standing[d.GapID] = d.Cause
				}
			}
		}
	}
	if docketings != 36 {
		t.Errorf("%d archived docketings read, want 36", docketings)
	}
	if !maps.Equal(got, wantKeptRegrades) {
		t.Errorf("raiser's regrades under an impasse docketing, by run %v, want %v", got, wantKeptRegrades)
	}
	if accepted != 0 {
		t.Errorf("%d accepted answer(s) to a docketed gap, want 0", accepted)
	}
}

// T-B13, R0 (8): AN ENGAGEMENT THAT OWES NONE IS NO EVENT. The engagements each archive's migration
// writes as no event, by run.
func TestUnowedEngagementsAreCounted(t *testing.T) {
	got, n := map[string]int{}, 0
	for _, name := range partBRuns(t) {
		man, _ := MigratedArchive(t, name)
		if k := len(man.UnowedEngagements); k > 0 {
			got[name], n = k, n+k
		}
	}
	if !maps.Equal(got, wantUnowedEngagements) || n != 14 {
		t.Errorf("%d unowed engagements, by run %v, want 14, %v", n, got, wantUnowedEngagements)
	}
}

// T-B13, R0 (5) and (6): the section mints whose reference keys no one heading, and the archived bench
// rulings off the docket's first, each counted over the archives.
func TestArchivedSectionsAndRulingsOffTheFirstAreCounted(t *testing.T) {
	missing, offFirst, rulings := map[string][]string{}, map[string][]string{}, 0
	for _, name := range partBRuns(t) {
		man, dir := MigratedArchive(t, name)
		if len(man.GapAnchors.SectionMissing) > 0 {
			missing[name] = man.GapAnchors.SectionMissing
		}
		run, err := record.OpenRun(dir)
		if err != nil {
			t.Fatal(err)
		}
		merged, err := record.MergedEvents(run)
		if err != nil {
			t.Fatal(err)
		}
		for i, e := range merged.Events {
			r, ok := recordpb.BodyAs[*recordpb.MotionRule](e)
			if !ok || r.GetDocket() == nil {
				continue
			}
			rulings++
			for _, d := range record.DocketingsOf(merged.Events[:i]) {
				if !d.Standing() {
					continue
				}
				if d.ID != r.GetDocket().GetDocketingId() {
					offFirst[name] = append(offFirst[name], r.GetDocket().GetDocketingId())
				}
				break
			}
		}
	}
	if rulings == 0 {
		t.Fatal("no archived docket ruling was read")
	}
	if !maps.EqualFunc(missing, wantSectionMissing, slices.Equal) {
		t.Errorf("section mints keying no one heading %v, want %v", missing, wantSectionMissing)
	}
	if !maps.EqualFunc(offFirst, wantOffFirst, slices.Equal) {
		t.Errorf("archived rulings off the docket's first %v, want %v", offFirst, wantOffFirst)
	}
}

// T-B13: WHETHER EACH ARCHIVED DOCKETING'S GAP IS AT IMPASSE ON ITS ROW'S PREFIX, under the run's own
// terms as migrated. Each docketing's gap is read by its exchanges on the record cut before the row.
func TestEachArchivedDocketingStatesWhetherItsGapWasAtImpasse(t *testing.T) {
	got := map[string][]string{}
	for _, name := range partBRuns(t) {
		db, dir := migratedDB(t, name)
		rows, err := db.Query(`SELECT "event_id", "gap_id" FROM "docketing" ORDER BY "event_id"`)
		if err != nil {
			t.Fatal(err)
		}
		type row struct {
			at  int64
			gap string
		}
		var ds []row
		for rows.Next() {
			var d row
			if err := rows.Scan(&d.at, &d.gap); err != nil {
				t.Fatal(err)
			}
			ds = append(ds, d)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
		for _, d := range ds {
			run := prefixOf(t, dir, d.at)
			p, err := record.RunParams(run)
			if err != nil {
				t.Fatal(err)
			}
			all, err := record.Exchanges(run, p)
			if err != nil {
				t.Fatal(err)
			}
			x := all[d.gap]
			if x == nil {
				got[name] = append(got[name], d.gap+" no exchange")
				continue
			}
			got[name] = append(got[name], fmt.Sprintf("%s impasse=%v exchanges=%d stalled=%d k=%d kmax=%d", d.gap, x.Impasse, x.Exchanges, x.Stalled, p.K, p.KMax))
		}
	}
	if !maps.EqualFunc(got, wantImpasseAtRow, slices.Equal) {
		for _, name := range slices.Sorted(maps.Keys(got)) {
			t.Errorf("%s: %q\nwant %q", name, got[name], wantImpasseAtRow[name])
		}
	}
}

// prefixOf is a copy of the migrated run at dir holding only the events before at.
func prefixOf(t *testing.T, dir string, at int64) record.Run {
	t.Helper()
	dst := recordtest.TmpRun(t)
	if err := os.CopyFS(filepath.Join(dst, "inputs"), os.DirFS(filepath.Join(dir, "inputs"))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dst, "records"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dst, "records", "record.db")
	in, err := os.Open(filepath.Join(dir, "records", "record.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	list := func(q string) (out []string) {
		rows, err := db.Query(q)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, tr := range list(`SELECT name FROM sqlite_master WHERE type = 'trigger'`) {
		if _, err := db.Exec(fmt.Sprintf(`DROP TRIGGER %q`, tr)); err != nil {
			t.Fatal(err)
		}
	}
	for _, tb := range list(`SELECT DISTINCT m.name FROM sqlite_master m JOIN pragma_table_info(m.name) c WHERE m.type = 'table' AND c.name = 'event_id'`) {
		if _, err := db.Exec(fmt.Sprintf(`DELETE FROM %q WHERE "event_id" >= ?`, tb), at); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`DELETE FROM "events" WHERE "id" >= ?`, at); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	run, err := record.OpenRun(dst)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

// The figures below are read off the migrated archives. wantImpasseAtRow states, per docketing, why its
// gap is or is not at impasse: the exchanges and stall its prefix holds against the run's two limits. 15
// of the 31 are under both limits (m38's G-ca807516 at none: no lens re-audits it before the row).
var (
	wantSupersedeOutcomes = map[string]int{"amended": 17, "closed_ancestor": 9, "cross_seat": 16, "moved_field": 41, "regraded": 3}
	wantAmendedLinks      = map[string]string{
		"2026-10-17_is-91-prime-m27":              "1 amended, 0 regraded",
		"2026-10-19_is-91-prime-m30":              "1 amended, 1 regraded",
		"2026-10-30_mersenne-31-prime-sum":        "1 amended, 1 regraded",
		"2026-11-04_eiffel-tower-height":          "1 amended, 0 regraded",
		"2026-11-11_eiffel-tower-height":          "5 amended, 0 regraded",
		"2026-11-14_is-91-prime-1883":             "7 amended, 0 regraded",
		"bundle-store/2026-10-31_is-91-prime-m37": "1 amended, 1 regraded",
	}
	wantUnderTombstone = map[string][]string{"2026-10-27_is-91-prime-m35.tar.gz": {"G-91f0c8e6 under G-1f1ae21f"}}
	// m29's regrade is on a docketing Translation 7 brings forward (a dropped moved-location link's
	// ancestor); the other six are the residue R0 counts.
	wantKeptRegrades      = map[string]int{"2026-10-18_is-91-prime-m29.tar.gz": 1, "2026-10-27_is-91-prime-m35.tar.gz": 5, "bundle-store/2026-10-31_is-91-prime-m37.tar.gz": 1}
	wantUnowedEngagements = map[string]int{
		"2026-10-24_is-91-prime-1565.tar.gz": 2, "2026-10-24_is-91-prime-m32.tar.gz": 1,
		"2026-11-04_eiffel-tower-height.tar.gz": 1, "2026-11-11_eiffel-tower-height.tar.gz": 4,
		"2026-11-14_is-91-prime-1883.tar.gz": 2, "2026-12-15_report-doctree-doclang.tar.gz": 1,
		"bundle-store/2026-10-31_is-91-prime-m37.tar.gz": 3,
	}
	wantSectionMissing = map[string][]string{"2026-10-09_is-91-prime-wave-a.tar.gz": {"G-22d16d99"}}
	wantOffFirst       = map[string][]string{"2026-10-27_is-91-prime-m35.tar.gz": {"D-a1159954"}, "2026-11-04_eiffel-tower-height.tar.gz": {"D-d5206bfb"}}
	wantImpasseAtRow   = map[string][]string{
		"2026-10-18_is-91-prime-m28.tar.gz": {
			"G-1e4a7bb0 impasse=true exchanges=3 stalled=2 k=2 kmax=2",
			"G-3a2c77c1 impasse=true exchanges=2 stalled=1 k=2 kmax=2",
		},
		"2026-10-18_is-91-prime-m29.tar.gz": {
			"G-bde527eb impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-c55e607d impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-237fed96 impasse=true exchanges=2 stalled=0 k=2 kmax=2",
			"G-6f6f47fb impasse=true exchanges=2 stalled=1 k=2 kmax=2",
		},
		"2026-10-19_is-91-prime-m30.tar.gz": {
			"G-97b44713 impasse=false exchanges=1 stalled=0 k=2 kmax=2",
		},
		"2026-10-24_is-91-prime-1565.tar.gz": {
			"G-f94c09fa impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-960d94a9 impasse=true exchanges=2 stalled=1 k=2 kmax=2",
			"G-620d9a8f impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-fe192a8a impasse=true exchanges=2 stalled=1 k=2 kmax=2",
			"G-5a88e946 impasse=false exchanges=1 stalled=0 k=2 kmax=2",
		},
		"2026-10-24_is-91-prime-m32.tar.gz": {
			"G-fbdd91f9 impasse=true exchanges=2 stalled=1 k=2 kmax=2",
		},
		"2026-10-27_is-91-prime-m35.tar.gz": {
			"G-91f0c8e6 impasse=true exchanges=2 stalled=2 k=2 kmax=2",
			"G-08b7972e impasse=true exchanges=2 stalled=2 k=2 kmax=2",
			"G-1f1ae21f impasse=true exchanges=2 stalled=1 k=2 kmax=2",
			"G-18a9b00c impasse=true exchanges=2 stalled=2 k=2 kmax=2",
			"G-af7292e8 impasse=true exchanges=2 stalled=2 k=2 kmax=2",
			"G-650ee728 impasse=false exchanges=1 stalled=0 k=2 kmax=2",
		},
		"2026-10-30_mersenne-31-prime-sum.tar.gz": {
			"G-221322e1 impasse=false exchanges=1 stalled=0 k=2 kmax=2",
		},
		"2026-11-04_eiffel-tower-height.tar.gz": {
			"G-72aab1f2 impasse=true exchanges=2 stalled=0 k=2 kmax=2",
			"G-42584956 impasse=true exchanges=2 stalled=0 k=2 kmax=2",
		},
		"2026-11-11_eiffel-tower-height.tar.gz": {
			"G-6e7c400f impasse=true exchanges=2 stalled=2 k=2 kmax=2",
		},
		"bundle-store/2026-10-31_is-91-prime-m37.tar.gz": {
			"G-8405d5e1 impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-584d152f impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-c3f84f98 impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-deced912 impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-deced912 impasse=false exchanges=1 stalled=0 k=2 kmax=2",
			"G-37347c3c impasse=false exchanges=1 stalled=1 k=2 kmax=2",
		},
		"bundle-store/2026-11-04_is-91-prime-m38.tar.gz": {
			"G-845422d8 impasse=true exchanges=2 stalled=2 k=2 kmax=2",
			"G-ca807516 impasse=false exchanges=0 stalled=0 k=2 kmax=2",
		},
		"2026-12-09_great-wall-leo-visibility.tar.gz": {"G-d00c430e impasse=true exchanges=3 stalled=0 k=2 kmax=2"},
		"2026-12-17_great-wall-leo.tar.gz":            {"G-b7387ead impasse=true exchanges=2 stalled=0 k=2 kmax=2", "G-92e331c8 impasse=true exchanges=2 stalled=0 k=2 kmax=2"},
		"2026-12-30_auditing-constitutions.tar.gz":    {"G-62d87d09 impasse=true exchanges=2 stalled=0 k=2 kmax=2", "G-17f818c8 impasse=true exchanges=2 stalled=1 k=2 kmax=2"},
	}
)
