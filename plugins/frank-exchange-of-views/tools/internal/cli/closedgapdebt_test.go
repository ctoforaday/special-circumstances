package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// A CLOSE IS FINAL (gblock, 2026-12-15): a reading debt a gap discharged stays discharged once the gap
// is closed, whether or not the gap's marker is still in the report. Release-fuzz seed 12 (PR #1889's
// branch, reproduced on main): voice's `refutes` debt was discharged by its closed gap, blue retired the
// closed gap's marker, the debt revived, once-per-cause held voice out, and the plan readied nobody for
// it — the run ended UNVERIFIED. Driven through the verbs as the seats drive them.

// closedGapBoard is a reading board with both citations read, so no blocker but what the test makes
// stands on a citation, and lensL's `refutes` reading of rdU3 against rdFree1 — a debt.
func closedGapBoard(t *testing.T) readingBoard {
	t.Helper()
	b := readingRunCast(t, rdReport, rdCited, rdBacked)
	b.mustRead(lensL, citeReading(b.c1, "supports")...)
	b.mustRead(lensK, citeReading(b.c2, "supports")...)
	b.mustRead(lensL, urlReading(rdU3, rdFree1, "refutes")...)
	return b
}

// debtOnFree1 reports whether lensL's reading debt on rdFree1 stands on the gate's list.
func (b readingBoard) debtOnFree1() bool {
	b.t.Helper()
	bs, err := record.PassBlockers(runtest.Open(b.t, b.runDir))
	if err != nil {
		b.t.Fatal(err)
	}
	for _, bl := range bs {
		if bl.Kind == record.BlockerReadingDebt && bl.Owner == lensL && bl.Subject == rdFree1 {
			return true
		}
	}
	return false
}

// closeGap is lensL's close of gap as not_a_defect.
func (b readingBoard) closeGap(gap string) {
	b.t.Helper()
	if _, err := run(b.t, "close", "--run", b.runDir, "--seat-id", lensL, "--id", gap, "--as", "not_a_defect", "--reason", "blue's argument held",
		"--verified-by", lensL, "--verified-with", "a reading of the source", "--verified-against", rdFree1); err != nil {
		b.t.Fatalf("the close of %s: %v", gap, err)
	}
}

// readingGap is lensL's `document` gap of the reading's class quoting rdFree1 — a `source` gap owes a
// live answer while its sentence stands, and no close of it is the subject here.
func (b readingBoard) readingGap() string {
	b.t.Helper()
	g, err := b.plainMint(lensL, rdFree1, "claim_contradicts_source")
	if err != nil {
		b.t.Fatalf("the gap on the reading: %v", err)
	}
	return g
}

// retireMarker is blue's retire of gap's marker off its sentence.
func (b readingBoard) retireMarker(gap string) (string, error) {
	b.t.Helper()
	return run(b.t, "retire", "--run", b.runDir, "--seat-id", blueSeat, "--anchor", gap, "--reason", "the gap is closed")
}

// planRelaysNoDebt fails the test where the chair's next plan relays a reading debt. Whether the plan
// strands the run is the record's test (TestARetiredClosedGapsMarkerStrandsNoDebt): every lens of this
// board is ready on its own account.
func (b readingBoard) planRelaysNoDebt() {
	b.t.Helper()
	if _, err := run(b.t, "register", "--run", b.runDir, "--seat-id", "red-chair"); err != nil {
		b.t.Fatal(err)
	}
	plan, err := record.PlanDispatch(runtest.Open(b.t, b.runDir))
	if err != nil {
		b.t.Fatal(err)
	}
	for _, bl := range plan.Blockers {
		if bl.Kind == record.BlockerReadingDebt {
			b.t.Errorf("the plan relays a reading debt %+v; why: %s", bl, strings.Join(plan.Why, " | "))
		}
	}
}

// A debt its gap discharged stays discharged after the closed gap's marker is retired, and the
// chair's next plan holds no debt.
func TestADebtItsClosedGapDischargedStaysDischargedPastTheMarkersRetire(t *testing.T) {
	b := closedGapBoard(t)
	if !b.debtOnFree1() {
		t.Fatal("the refutes reading left no debt")
	}
	g := b.readingGap()
	if b.debtOnFree1() {
		t.Fatal("the gap quoting the sentence did not discharge the debt")
	}
	b.closeGap(g)
	b.sit(lensL)
	if b.debtOnFree1() {
		t.Fatal("the close revived the debt")
	}
	if out, err := b.retireMarker(g); err != nil {
		t.Fatalf("the retire of the closed gap's marker: %v\n%s", err, out)
	}
	if strings.Contains(readReport(t, b.runDir), g) {
		t.Fatalf("the retire left %s's marker in the report", g)
	}
	if b.debtOnFree1() {
		t.Error("the retire of the closed gap's marker revived the debt it discharged")
	}
	b.planRelaysNoDebt()
}

// THE CONTROL, A GAP NOT CLOSED: its marker is not retired (F14 refuses the write, naming the gap
// open), and the gap, still on its sentence, keeps the debt discharged.
func TestAnOpenGapsMarkerIsNotRetiredAndItsDebtStaysDischarged(t *testing.T) {
	b := closedGapBoard(t)
	g := b.readingGap()
	out, err := b.retireMarker(g)
	mustRefuse(t, err, out, "marker of gap "+g+", which is open")
	if !strings.Contains(readReport(t, b.runDir), g) {
		t.Errorf("the refused retire took %s's marker out", g)
	}
	if b.debtOnFree1() {
		t.Error("the open gap's debt stands after the refused retire")
	}
}

// THE CONTROL, A GAP CLOSED BEFORE THE READING'S SITTING: the lens read after that adjudication and
// found against anew, so the old gap discharges nothing — marker in the report or retired.
func TestAGapClosedBeforeTheReadingsSittingDischargesNothingAfterItsRetire(t *testing.T) {
	b := closedGapBoard(t)
	g := b.readingGap()
	b.closeGap(g)
	b.sit(lensL)
	b.mustRead(lensL, urlReading(rdU3, rdFree1, "refutes")...)
	if !b.debtOnFree1() {
		t.Fatal("the reading after the close left no debt")
	}
	if out, err := b.retireMarker(g); err != nil {
		t.Fatalf("the retire of the closed gap's marker: %v\n%s", err, out)
	}
	if !b.debtOnFree1() {
		t.Error("the retire of a gap closed before the reading's sitting discharged the reading's debt")
	}
}
