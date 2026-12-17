package view

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// T-B53: THE LEDGER AND THE ARCHIVE PRINT A GAP'S CURRENT WORDING: the open row's problem, fix and
// check, the closure index's problem and the archive's problem, and none of the mint's.
func TestTheLedgerAndTheArchivePrintTheAmendedWording(t *testing.T) {
	runDir := t.TempDir()
	const seat = "red-chair"
	mint := func(id string) *record.Event {
		return recordtest.At(t, seat, seat+":mint:"+id, &recordpb.Mint{GapId: proto.String(id), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			Problem: proto.String("minted problem " + id), RequiredFix: proto.String("minted fix"), AcceptanceCheck: proto.String("minted check"),
			CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Location: proto.String("§2"), Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM),
			Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)})
	}
	amend := func(id string) *record.Event {
		return recordtest.At(t, seat, seat+":amend:"+id, &recordpb.Amend{GapId: proto.String(id), Basis: proto.String("narrower"),
			Problem: proto.String("current problem " + id), RequiredFix: proto.String("current fix"), AcceptanceCheck: proto.String("current check")})
	}
	writeShard(t, runDir, []*record.Event{mint("G1"), mint("G2"), amend("G1"), amend("G2"),
		recordtest.At(t, seat, seat+":close:G2", &recordpb.Close{GapId: proto.String("G2"), Prose: proto.String("verified"), ClosureClass: recordtest.P(recordpb.Disposition_DISPOSITION_REPAIRED),
			AnchorSeat: proto.String("L1"), AnchorTool: proto.String("git show"), AnchorTarget: proto.String("7bc501e:f")})})
	ledger, archive := md(t, runDir, "ledger"), md(t, runDir, "archive")
	for _, w := range []string{"### G1 — current problem G1", "required_fix: current fix", "acceptance_check: current check", "G2 | repaired | current problem G2"} {
		if !strings.Contains(ledger, w) {
			t.Errorf("the ledger does not hold %q:\n%s", w, ledger)
		}
	}
	if !strings.Contains(archive, "current problem G2") {
		t.Errorf("the archive does not hold the closed gap's current problem:\n%s", archive)
	}
	if strings.Contains(ledger+archive, "minted ") {
		t.Errorf("a view prints the mint's wording:\n%s\n%s", ledger, archive)
	}
}
