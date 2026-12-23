package report

import (
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE BASIS BLOCK: what the outcome stamp rests on, under it and before the Question line, in two
// layout rows. Tool-written report text is the subject's alone (m30), so the block holds no sentence a
// seat wrote and no line about how the run went:
//
//   - the coverage lines, in the subject's voice: each part of the question the report does not answer
//     (coverageSentence), or that it answers every part;
//   - the basis table, record fields and no prose: the outcome, each open gap as it stands with its
//     class, its location and its materiality, and where the bench's certification renders.
//
// The table points; it explains nothing. What the outcome means is run.md's (The verdict's basis), a
// gap's argument is docket.md's (The board), and the bench's statement is debate.md's (Bench
// disposition, beside the record's counts at it) — so each row links the document and names the
// section. A fragment would not do: report.html and a markdown reader slug a heading differently.

const (
	coverageLine = "**Coverage:**"
	basisLine    = "| Basis |"

	everyPartAnswered = "Every part of the question is answered in this report."
	notMaterial       = "not material"
	material          = "material"
)

// coverageLines is the basis block's coverage: one line per question part not covered, in the
// record's order; or, where the record holds parts and every one is covered, the one line saying so.
// "" where neither is true of the record — no part, or a part with no coverage recorded and none not
// covered — because "every part" is then a claim the record does not make.
func coverageLines(parts []record.QuestionPartRow) string {
	var out []string
	every := len(parts) > 0
	for _, p := range parts {
		if s := coverageSentence(p); s != "" {
			out = append(out, coverageLine+" "+s)
		}
		every = every && p.Coverage == recordpb.Word(recordpb.PartCoverage_PART_COVERAGE_COVERED)
	}
	if every {
		return coverageLine + " " + everyPartAnswered
	}
	return strings.Join(out, "\n\n")
}

// basisTable is the basis block's table: the outcome word, each open gap that is not material, each
// open material gap where the outcome is a ceiling or a halt (no PASS stands over one), and the bench's
// certification where the record holds one. A list with nothing in it says none.
func basisTable(o *recordpb.Outcome, open []record.GapJSON, certified bool) string {
	var b strings.Builder
	row := func(field, value string) { b.WriteString("| **" + field + "** | " + value + " |\n") }
	b.WriteString(basisLine + " |\n|---|---|\n")
	word := "PENDING"
	if o != nil {
		word = outcomeWord(o)
	}
	row("Outcome", word+" · "+link(verdictBasisHeading, FileRun))
	gaps := func(one, many, materiality string, want bool) {
		n := 0
		for _, g := range open {
			if g.Material == want {
				row(one, strings.Join([]string{cell(g.Class), cell(gapPlace(g)), materiality, link(boardHeading, FileDocket)}, " · "))
				n++
			}
		}
		if n == 0 {
			row(many, "none")
		}
	}
	gaps("Open defect", "Open defects", notMaterial, false)
	if o != nil && (o.GetVerdict() == recordpb.RunOutcome_RUN_OUTCOME_CEILING || o.GetVerdict() == recordpb.RunOutcome_RUN_OUTCOME_HALTED) {
		gaps("Open material defect", "Open material defects", material, true)
	}
	if certified {
		row("Bench certification", link(benchDisposition, FileDebate))
	} else {
		row("Bench certification", "none")
	}
	return b.String()
}

// gapPlace is where an open gap stands, as a field: the report's own sentence while the gap's anchor
// is in it, else the location's state (gone, unrendered); for a gap about a section, that section's
// heading, the report's own; and for a gap about anything else, the kind of thing it is about, whose
// reference is a record id. The text a lens typed at the mint is never shown.
func gapPlace(g record.GapJSON) string {
	switch {
	case g.AboutKind == recordpb.Word(recordpb.AboutKind_ABOUT_KIND_SECTION) && g.AboutRef != "":
		return g.AboutKind + ": " + anchor.Concise(g.AboutRef)
	case g.AboutKind != "":
		return g.AboutKind
	case g.LocationState == record.LocationMarked:
		return anchor.Concise(g.Location)
	default:
		return g.LocationState
	}
}

// link is a link to a document of the set, named by the section it opens on.
func link(section, file string) string { return "[" + section + "](" + file + ")" }

// certifiedOf is whether the record holds a certification, which debate.md renders under Bench
// disposition.
func certifiedOf(evs []*record.Event) bool {
	for _, e := range evs {
		if _, ok := recordpb.BodyAs[*recordpb.Certify](e); ok {
			return true
		}
	}
	return false
}
