package migrate_test

import (
	"slices"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// AN ARCHIVED QUESTION PART CHECK THAT STATES NO REASON IS WRITTEN AS NO EVENT, AND LISTED
// (EventSchema 87). A check is the logic lens's judgement with its reason, and the doctree run was
// written at EventSchema 85, where the check held the judgement alone: ten checks, none with a reason.
// Nothing is synthesized for a reason no seat gave, so migrated, the record holds no check, the
// manifest lists each one by its source id, no act is refused, every part with coverage reads
// unchecked, and the run's stored outcome and PASSes are the archive's, carried as history.
func TestAReasonlessPartCheckLeavesAnArchivedRun(t *testing.T) {
	const archive = "2026-12-15_report-doctree-doclang.tar.gz"
	src := openRO(t, recordtest.RequireArchive(t, archive))
	checks := int64sOf(t, src, `SELECT "event_id" FROM "question_part_check" ORDER BY "event_id"`)
	covered := countOf(t, src, `SELECT count(DISTINCT "part_id") FROM "question_part" WHERE "supersedes_coverage" IS NOT NULL`)
	outcomes := wordsOf(t, src, `SELECT "verdict" FROM "outcome" ORDER BY "event_id"`)
	passes := countOf(t, src, `SELECT count(*) FROM "gate"`)
	if len(checks) != 10 || covered != 10 || !slices.Equal(outcomes, []string{"verified"}) || passes != 1 {
		t.Fatalf("the archive holds %d question part check(s) %v, %d part(s) with coverage, outcomes %v and %d PASS(es); this test was written against 10, 10, [verified] and 1",
			len(checks), checks, covered, outcomes, passes)
	}

	res, dst := migrateArchive(t, archive)
	if len(res.Refusals) != 0 {
		t.Fatalf("%d refusal(s); the first: %+v", len(res.Refusals), res.Refusals[0])
	}
	if !slices.Equal(res.ReasonlessPartChecks, checks) {
		t.Errorf("the manifest lists reasonless part checks %v, want every archived check %v", res.ReasonlessPartChecks, checks)
	}
	if res.In["question_part_check"] != len(checks) || res.Out["question_part_check"] != 0 {
		t.Errorf("question part checks: %d in, %d out; want %d in and none out", res.In["question_part_check"], res.Out["question_part_check"], len(checks))
	}
	ddb := openRO(t, dst.Dir())
	if n := countOf(t, ddb, `SELECT count(*) FROM "question_part_check"`); n != 0 {
		t.Errorf("the migrated record holds %d question part check(s), want none: no archived check states a reason", n)
	}
	parts, err := record.QuestionParts(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != covered {
		t.Errorf("the migrated record holds %d question part(s), want the archive's %d", len(parts), covered)
	}
	for _, p := range parts {
		if p.State != record.PartUnchecked || p.CheckedBy != "" || p.Check != "" {
			t.Errorf("part %s reads %s, checked by %q with reason %q; want unchecked, with no check standing", p.ID, p.State, p.CheckedBy, p.Check)
		}
	}
	if got := wordsOf(t, ddb, `SELECT "verdict" FROM "outcome" ORDER BY "event_id"`); !slices.Equal(got, outcomes) {
		t.Errorf("the migrated record's outcomes are %v, want the archive's %v", got, outcomes)
	}
	if n := countOf(t, ddb, `SELECT count(*) FROM "gate"`); n != passes {
		t.Errorf("the migrated record holds %d PASS(es), want the archive's %d", n, passes)
	}

	// A RUN WITH NO SUCH CHECK STATES AN EMPTY LIST, never a null one.
	if other, _ := migrateArchive(t, "2026-11-14_is-91-prime-1883.tar.gz"); other.ReasonlessPartChecks == nil || len(other.ReasonlessPartChecks) != 0 {
		t.Errorf("a run with no question part check lists %v, want a stated empty list", other.ReasonlessPartChecks)
	}
}
