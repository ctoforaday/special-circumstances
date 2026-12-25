package report

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE COVERAGE LINES ARE THE SUBJECT'S, ONE PER PART THE REPORT DOES NOT ANSWER, and "every part" is
// said only where it is true of a part the record holds: over no part, or over a part with no coverage
// recorded, the sentence would claim what the record does not.
func TestTheCoverageLinesStateEachPartNotAnsweredOrThatEveryPartIs(t *testing.T) {
	covered := record.QuestionPartRow{ID: "S-1", Text: "What does it cost?", Coverage: recordpb.Word(recordpb.PartCoverage_PART_COVERAGE_COVERED)}
	unobtained := record.QuestionPartRow{ID: "S-2", Text: "Who funds it?", Coverage: recordpb.Word(recordpb.PartCoverage_PART_COVERAGE_NOT_OBTAINED)}
	excluded := record.QuestionPartRow{ID: "S-3", Text: "Is it legal in Peru", Coverage: recordpb.Word(recordpb.PartCoverage_PART_COVERAGE_EXCLUDED)}
	unrecorded := record.QuestionPartRow{ID: "S-4", Text: "How fast is it?"}
	for _, c := range []struct {
		name  string
		parts []record.QuestionPartRow
		want  string
	}{
		{"every part covered", []record.QuestionPartRow{covered, covered},
			"**Coverage:** Every part of the question is answered in this report."},
		{"one line per part not covered, in the record's order", []record.QuestionPartRow{covered, unobtained, excluded},
			"**Coverage:** *Who funds it* is not answered here: its sources could not be obtained.\n\n" +
				"**Coverage:** *Is it legal in Peru* is not answered here: it lies outside this report's answer."},
		{"no part on the record", nil, ""},
		{"a part with no coverage recorded is not answered", []record.QuestionPartRow{covered, unrecorded}, ""},
		{"a part with no coverage beside one not covered", []record.QuestionPartRow{unrecorded, excluded},
			"**Coverage:** *Is it legal in Peru* is not answered here: it lies outside this report's answer."},
	} {
		if got := coverageLines(c.parts); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

// THE BASIS TABLE IS RECORD FIELDS, A ROW EACH, AND NO SENTENCE. Its location cell is the report's own
// sentence while the gap's anchor, or the citation's or computation's the gap is about, stands in it
// and the location's state otherwise; an inquiry is named by its question and a question part by its
// text. So no text a lens typed and no record id reaches report.md; its links name the section they
// open.
func TestTheBasisTableIsTheRecordsFields(t *testing.T) {
	gap := func(class, state, loc string, material bool) record.GapJSON {
		return record.GapJSON{ID: "G-00000001", Open: true, Class: class, LocationState: state, Location: loc, Material: material}
	}
	minor := gap("report_voice", record.LocationMarked, "The pump | draws 3 W at idle.", false)
	goneMinor := gap("citation_unsupported", record.LocationGone, "what the lens typed when it minted", false)
	about := record.GapJSON{ID: "G-00000003", Open: true, Class: "coverage_misstated", AboutKind: "question", AboutRef: "S-00000001", Location: "the lens's words"}
	section := record.GapJSON{ID: "G-00000004", Open: true, Class: "spec_underspecification", AboutKind: "section", AboutRef: "Findings", Location: "the lens's words"}
	major := gap("logic_error", record.LocationMarked, "Therefore the pump never fails.", true)
	onAnchor := func(class, ref string, material bool) record.GapJSON {
		return record.GapJSON{ID: "G-00000005", Open: true, Class: class, AboutKind: "anchor", AboutRef: ref, Location: "the lens's words", Material: material}
	}
	onComputation := onAnchor("derivation_status_overclaim", "K-00000001", true)
	onCitation := onAnchor("citation_unsupported", "C-00000001", false)
	onGone := onAnchor("derivation_status_overclaim", "K-00000002", true)
	inquiry := record.GapJSON{ID: "G-00000006", Open: true, Class: "invalid_inference", AboutKind: "inquiry", AboutRef: "Q-00000001", Location: "the lens's words"}
	whole := record.GapJSON{ID: "G-00000007", Open: true, Class: "coverage_misstated", AboutKind: "question", Location: "the lens's words"}
	onGap := record.GapJSON{ID: "G-00000008", Open: true, Class: "logic_error", AboutKind: "gap", AboutRef: "G-00000001", Location: "the lens's words"}
	texts := map[string]string{"Q-00000001": "Does the pump run dry?", "S-00000001": "Who funds the pump?", "K-00000001": "Eight of the 56 lines direct a seat.", "C-00000001": "The pump | ships in March."}
	outcome := func(v recordpb.RunOutcome) *recordpb.Outcome {
		return &recordpb.Outcome{Verdict: recordtest.P(v), VerdictBasis: proto.String(record.VerdictDerived)}
	}
	const head = "| Basis | |\n|---|---|\n"
	for _, c := range []struct {
		name      string
		o         *recordpb.Outcome
		open      []record.GapJSON
		certified bool
		want      string
	}{
		{"a PASS with nothing open and no certification", outcome(recordpb.RunOutcome_RUN_OUTCOME_VERIFIED), nil, false, head +
			"| **Outcome** | VERIFIED · [The verdict's basis](run.md) |\n" +
			"| **Open defects** | none |\n" +
			"| **Bench certification** | none |\n"},
		{"a PASS lists each open gap that is not material, as it stands", outcome(recordpb.RunOutcome_RUN_OUTCOME_QUALIFIED), []record.GapJSON{minor, goneMinor, about, section, inquiry, whole, onGap}, true, head +
			"| **Outcome** | QUALIFIED · [The verdict's basis](run.md) |\n" +
			"| **Open defect** | report_voice · The pump \\| draws 3 W at idle. · not material · [The board](docket.md) |\n" +
			"| **Open defect** | citation_unsupported · gone · not material · [The board](docket.md) |\n" +
			"| **Open defect** | coverage_misstated · question: Who funds the pump? · not material · [The board](docket.md) |\n" +
			"| **Open defect** | spec_underspecification · section: Findings · not material · [The board](docket.md) |\n" +
			"| **Open defect** | invalid_inference · inquiry: Does the pump run dry? · not material · [The board](docket.md) |\n" +
			"| **Open defect** | coverage_misstated · question · not material · [The board](docket.md) |\n" +
			"| **Open defect** | logic_error · gap · not material · [The board](docket.md) |\n" +
			"| **Bench certification** | [Bench disposition](debate.md) |\n"},
		{"a ceiling lists the material ones apart", outcome(recordpb.RunOutcome_RUN_OUTCOME_CEILING), []record.GapJSON{major, minor}, false, head +
			"| **Outcome** | CEILING-TERMINATED · [The verdict's basis](run.md) |\n" +
			"| **Open defect** | report_voice · The pump \\| draws 3 W at idle. · not material · [The board](docket.md) |\n" +
			"| **Open material defect** | logic_error · Therefore the pump never fails. · material · [The board](docket.md) |\n" +
			"| **Bench certification** | none |\n"},
		{"a gap about an anchor stands at the anchor's sentence, and is gone where the report holds no marker of it", outcome(recordpb.RunOutcome_RUN_OUTCOME_CEILING), []record.GapJSON{onComputation, onCitation, onGone}, false, head +
			"| **Outcome** | CEILING-TERMINATED · [The verdict's basis](run.md) |\n" +
			"| **Open defect** | citation_unsupported · The pump \\| ships in March. · not material · [The board](docket.md) |\n" +
			"| **Open material defect** | derivation_status_overclaim · Eight of the 56 lines direct a seat. · material · [The board](docket.md) |\n" +
			"| **Open material defect** | derivation_status_overclaim · gone · material · [The board](docket.md) |\n" +
			"| **Bench certification** | none |\n"},
		{"a halt with no material gap open says none", outcome(recordpb.RunOutcome_RUN_OUTCOME_HALTED), nil, true, head +
			"| **Outcome** | HALTED · [The verdict's basis](run.md) |\n" +
			"| **Open defects** | none |\n" +
			"| **Open material defects** | none |\n" +
			"| **Bench certification** | [Bench disposition](debate.md) |\n"},
		{"no outcome yet", nil, []record.GapJSON{major}, false, head +
			"| **Outcome** | PENDING · [The verdict's basis](run.md) |\n" +
			"| **Open defects** | none |\n" +
			"| **Bench certification** | none |\n"},
	} {
		got := basisTable(c.o, c.open, texts, c.certified)
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		for _, never := range []string{"G-0", "S-0", "Q-0", "K-0", "C-0", "the lens's words", "what the lens typed"} {
			if strings.Contains(got, never) {
				t.Errorf("%s: the basis table carries %q, which is a record id or a lens's own text:\n%s", c.name, never, got)
			}
		}
	}
}

// THE CERTIFICATION ROW LINKS ONLY WHERE THE DEBATE RENDERS ONE: a certify on the record (its
// statement is required at the write, and debate() renders every certify under Bench disposition).
func TestTheBasisLinksTheBenchDispositionOnlyWhenACertificationStands(t *testing.T) {
	reg := recordtest.Event(t, "red-chair", &recordpb.Register{})
	if certifiedOf([]*record.Event{reg}) {
		t.Error("a record with no certify reads as certified")
	}
	said := recordtest.Event(t, "judge", &recordpb.Certify{Statement: proto.String("re-examine the cost model")})
	if !certifiedOf([]*record.Event{reg, said}) {
		t.Error("a certify with a statement does not read as certified")
	}
}
