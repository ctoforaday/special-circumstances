package record

import (
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// Statement is what a gap's raiser states its subject should become, the offer its author's accept
// (--accept G) takes: a pair (Location, FixNew) — the mint's prescription, or the pair a later
// closing of the raiser's states — or a retire of the anchor its closing states. A closing that
// states no text (--no-text) withdraws every earlier offer, and leaves Withdrawn.
type Statement struct {
	Location, FixNew string
	Retire           bool
	Withdrawn        bool
	// Wording and Grades are a closing's statement on a gap about a gap: the wording and grades the
	// gap it is about should carry (Closing.problem… and severity…); nil where it states neither.
	Wording *recordpb.Amend
	Grades  *recordpb.Regrade
	// AboutRef is what the gap is about where it is not a sentence: the anchor a retire takes.
	AboutRef string
}

// States reports whether the raiser offers anything its author's accept would take.
func (s Statement) States() bool {
	return s.FixNew != "" || s.Retire || s.Wording != nil || s.Grades != nil
}

// statementAt is gap g's standing statement on q's record: the latest of its prescription in force —
// the mint's, or its latest amend's — and the raiser's closing that states one; found false for an
// unknown gap. AN AMEND OF G RESTATES ITS DEMAND, so the floor is g's latest amend, whatever it
// restates: a raiser's closing filed before it states nothing the author's accept could take. The
// amend ends every span standing on G but grade movement's (concessions' amend arm, which
// docketingsAt and the proposals read): grade movement states no party's position, so a closing it
// holds was never a statement.
func statementAt(q recordsql.Querier, g string) (Statement, bool, error) {
	loc, fix, found, err := prescriptionAt(q, g)
	if err != nil || !found {
		return Statement{}, found, err
	}
	var ref string
	if _, err := queryRowAt(q, []any{&ref}, `SELECT COALESCE("about_ref", '') FROM "mint" WHERE "gap_id" = ?`, g); err != nil {
		return Statement{}, true, err
	}
	st := Statement{Location: loc, FixNew: fix}
	evs, _, err := eventsAt(q)
	if err != nil {
		return st, true, err
	}
	amended := -1 // the place in evs of g's latest amend
	concessions(evs, func(i int, c concession) {
		if c.amend && c.gap == g {
			amended = i
		}
	})
	raiser := ""
	for i, e := range evs {
		body, ok := recordpb.Body(e)
		if !ok {
			continue
		}
		switch b := body.(type) {
		case *recordpb.Mint:
			if b.GetGapId() == g {
				raiser = e.GetSeatId()
			}
		case *recordpb.Closing:
			if b.GetGapId() != g || e.GetSeatId() != raiser || raiser == "" || i < amended {
				continue
			}
			switch {
			case b.GetNoText():
				st = Statement{Withdrawn: true}
			case b.GetRetire():
				st = Statement{Retire: true}
			case b.GetFixNew() != "":
				st = Statement{Location: b.GetLocation(), FixNew: b.GetFixNew()}
			case closingWording(b) || closingGrades(b):
				st = Statement{}
				if closingWording(b) {
					st.Wording = &recordpb.Amend{Problem: b.Problem, RequiredFix: b.RequiredFix, AcceptanceCheck: b.AcceptanceCheck}
				}
				if closingGrades(b) {
					st.Grades = &recordpb.Regrade{Severity: b.Severity, Likelihood: b.Likelihood, Impact: b.Impact, ComplexityCost: b.ComplexityCost}
				}
			}
		}
	}
	st.AboutRef = ref
	return st, true, nil
}

// StatementOf is gap g's standing statement on run's record (statementAt).
func StatementOf(run Run, g string) (st Statement, found bool, err error) {
	err = readSnapshot(run, func(q recordsql.Querier) error {
		if noRecord(q) {
			return nil
		}
		st, found, err = statementAt(q, g)
		return err
	})
	return st, found, err
}

// Statement is statementAt asked of the landing record.
func (l *Landing) Statement(g string) (Statement, bool, error) { return statementAt(l.w.q, g) }
