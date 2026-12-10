package report

import (
	"fmt"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// ONE SECTION FOR EVERY ADJUDICATED EXCHANGE, joined on the motion id (#344).
//
// A motion has an id, so an ask and its answer are one row.
//
// It reads through record.Motions, the one read of the one motion vocabulary.
func motions(fam record.Family) string {
	ms := record.MotionsOf(fam.Events, fam.At)
	ds := record.DocketingsOf(fam.Events)
	if len(ms) == 0 && len(ds) == 0 {
		return ""
	}
	var rows []string
	unruled := 0
	// A DOCKETING IS THE TOOL'S ROW PUTTING A GAP BEFORE THE BENCH, and the bench's ruling answers it.
	// One that holds a proposal is answered on that proposal's row, below; every other is a row of its
	// own, its basis the question and the ruling its answer.
	for _, d := range ds {
		if d.MotionID == "" {
			rows = append(rows, docketingRow(d, &unruled))
		}
	}
	for _, m := range ms {
		rows = append(rows, motionRow(m, &unruled))
	}
	out := "Every contested question and how it was answered: the gaps put before the bench and its rulings on them, docket motions, petitions, rulings on proposed inquiries, and the chair's positions on a PASS it withheld. One id each — an ask and its answer are one row.\n\n" +
		strings.Join(rows, "\n")
	if unruled > 0 {
		out += fmt.Sprintf("\n\n**%d question(s) received no ruling.** A docketing or a motion is answered before the debate moves on; one with no ruling means that sitting is missing, not that the ask was withdrawn.", unruled)
	}
	return out
}

// docketingRow is a docketing's row: the gap, why it is before the bench, the basis, and the ruling —
// or, where an act ended it unruled first, that, or that it stands unruled.
func docketingRow(d *record.Docketing, unruled *int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- **%s** · docketing %s · cause %s", d.ID, d.GapID, recordpb.Word(d.Cause))
	if d.Basis != "" {
		fmt.Fprintf(&b, "\n  - asked: %s", inItem(d.Basis, "    "))
	}
	switch {
	case d.Ruled():
		fmt.Fprintf(&b, "\n  - **ruled %s** by %s", d.Word(), d.RulingSeat)
		if o := d.Ruling.GetOpinion(); o != "" {
			fmt.Fprintf(&b, " — %s", inItem(o, "    "))
		}
	case d.Standing():
		*unruled++
		b.WriteString("\n  - **NOT RULED.** The gap is before the bench and no answer is on the record.")
	default:
		fmt.Fprintf(&b, "\n  - ended unruled: %s, written after it and before the bench ruled, ended it.", endedByAct(d))
	}
	return b.String()
}

// endedByAct names the act that ended docketing d unruled, read off the record at its end. The raiser's
// accept of a proposal ends only the docketing holding it, which is answered on the proposal's row.
func endedByAct(d *record.Docketing) string {
	by, via := d.EndedBy()
	switch by {
	case record.EndClose:
		return "the close of gap " + d.GapID
	case record.EndStatementAccepted:
		return "the author's accept of the raiser's statement on gap " + d.GapID
	case record.EndAmend:
		return "an amend of gap " + d.GapID
	case record.EndBenchApplied:
		return fmt.Sprintf("the bench's for-raiser application of the statement on %s, a gap about %s", via, d.GapID)
	case record.EndAuthorTook:
		return fmt.Sprintf("the author's accept of the statement on %s, a gap about %s", via, d.GapID)
	}
	return "an act the record names no end kind for"
}

// atSitting names a writer and the sitting it acted in. A writer that sits in no sitting — the
// harness — has no sitting number, and none is printed.
func atSitting(who string, sitting int) string {
	if sitting == 0 {
		return who
	}
	return fmt.Sprintf("%s #%d", who, sitting)
}

func motionRow(m *record.Motion, unruled *int) string {
	var b strings.Builder
	filer := m.Filer
	if filer == "" {
		filer = "the record does not say"
	}
	fmt.Fprintf(&b, "- **%s** · %s · filed by %s", m.ID, motionHead(m), atSitting(filer, m.Sitting))
	if m.Basis != "" {
		fmt.Fprintf(&b, "\n  - asked: %s", inItem(m.Basis, "    "))
	}
	if m.Relief != "" {
		// The OPERATIVE half of a granted ruling, distinct from the reasoning (#330).
		fmt.Fprintf(&b, "\n  - relief sought: %s", inItem(m.Relief, "    "))
	}
	if m.Ruled() {
		fmt.Fprintf(&b, "\n  - **ruled %s** by %s", m.Ruling, atSitting(m.RulingBy, m.RulingSitting))
		if m.Opinion != "" {
			fmt.Fprintf(&b, " — %s", inItem(m.Opinion, "    "))
		}
		// THE ORDER A GRANT BINDS THE SEATS TO, beside the reasoning it follows from.
		if m.RulingRelief != "" {
			fmt.Fprintf(&b, "\n  - **relief ordered**, binding %s: %s", m.RulingBinds, inItem(m.RulingRelief, "    "))
		}
		// The work an upheld position names, and the direction it owes.
		switch {
		case m.Work.Lens != "":
			fmt.Fprintf(&b, "\n  - work named: lens %s — %s", m.Work.Lens, inItem(m.Work.Direction, "    "))
		case len(m.Work.GapIDs) > 0:
			fmt.Fprintf(&b, "\n  - work named: gaps %s, each sent back for one more exchange — %s", strings.Join(m.Work.GapIDs, ", "), inItem(m.Work.Direction, "    "))
		}
	} else {
		// THE ABSENCE IS THE INTERESTING CASE and must not fold into the empty set: an unruled
		// motion means the sitting did not happen, which reads identically to no motion at all
		// unless it is said.
		*unruled++
		b.WriteString("\n  - **NOT RULED.** The ask is on the record and no answer is.")
	}
	return b.String()
}

// motionHead names what the motion is ABOUT, from the subject's own fields.
func motionHead(m *record.Motion) string {
	switch m.Subject {
	case "petition":
		return "petition (" + m.Fields["class"] + ")"
	case "inquiry":
		return "inquiry " + m.Fields["inquiry_id"]
	case "position":
		// THE CLASS BINDS THE HEARING: one that is always material is upheld, never overruled.
		if c, ok := record.GapClassOf(m.Fields["class"]); ok {
			return fmt.Sprintf("the chair's position on a PASS it withheld, over a defect of class %s (material: %s)", m.Fields["class"], recordpb.Word(recordpb.MaterialDefault(c)))
		}
		return "the chair's position on a PASS it withheld"
	case "docket":
		// THE SECOND SUBJECT THAT IS ABOUT A GAP, and the row is unreadable without it. Left to
		// the default arm this renders as the bare word "docket" — the bench's disposition of a
		// specific gap, printed as a row naming no gap at all, in the section whose whole promise
		// is "an ask and its answer are one row".
		return "docket " + m.Fields["gap_id"]
	default:
		return m.Subject
	}
}
