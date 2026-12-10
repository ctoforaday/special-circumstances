package fuzz

import (
	"slices"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// staleOnSubjectTries bounds the gaps on a gap the drive mints in a run.
const staleOnSubjectTries = 3

// subjectAct is one act of a gap's minter the stale drive asks for: its answer on gap g2, about its gap g,
// by an amend or a regrade of g. done is closed once the minter's own sitting has recorded it or met the
// record's refusal, or has returned without serving it.
type subjectAct struct {
	minter, verb, g, g2 string
	landed              bool
	done                chan struct{}
}

// staleOnASubject drives a Stale event once a run, through the one path parallel lenses share a subject on
// (plans/findings-fold.md §III.B7; the stale gate, lead call 2026-11-27): this lens raises a gap G2 on the
// open gap G of a lens sitting beside it, G's minter amends G naming G2 while this lens's sitting is open,
// and this lens's regrade of G2 — read off the G its sitting opened on — is refused stale naming the
// amend, then recorded again (admitFresh). G2 is graded low on every axis, so it holds no PASS and asks
// nothing more of the run. An amend the record refuses (G docketed, or already amended in its minter's
// sitting), or a minter that returns without serving it, leaves G2 standing and the drive tries again, at
// most staleOnSubjectTries tries.
//
// ONLY THE MINTER'S OWN SITTING ACTS AS THE MINTER (serveSubjectActs): the drive asks it and waits. A seat
// holds one amend and one regrade of a gap a sitting, so an act recorded for it from this lens's goroutine
// meets the minter's own drawn one, in whichever order the two goroutines ran (r4j/runs/final-19-4, seed
// 19: the drawn regrade of G refused as the sitting's second).
func (r *runner) staleOnASubject(seatID string) {
	r.mu.Lock()
	over := r.staleOnSubject || r.staleOnSubjectMints >= staleOnSubjectTries
	r.mu.Unlock()
	if over {
		return
	}
	b, ok := r.board()
	if !ok {
		return
	}
	open := r.openGaps()
	var g, minter string
	for _, e := range b.Events {
		m, ok := recordpb.BodyAs[*recordpb.Mint](e)
		if !ok || m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_GAP || !strings.HasPrefix(e.GetSeatId(), "red-lens") ||
			e.GetSeatId() == seatID || !slices.Contains(open, m.GetGapId()) || !r.sitsNow(e.GetSeatId()) || r.beforeTheBench(m.GetGapId()) || r.playsParty(m.GetGapId()) {
			continue
		}
		g, minter = m.GetGapId(), e.GetSeatId()
		break
	}
	if g == "" {
		return
	}
	// A TRY IS TAKEN UNDER THE LOCK BEFORE THE MINT: lenses sit concurrently, so a count read and
	// raised apart lets each sitting lens past the bound.
	r.mu.Lock()
	done := r.staleOnSubject || r.staleOnSubjectMints >= staleOnSubjectTries
	if !done {
		r.staleOnSubjectMints++
	}
	r.mu.Unlock()
	if done {
		return
	}
	out, err := r.exec(withJSON([]string{"mint", "--seat-id", seatID, "--key", "on-" + g, "--about-kind", "gap", "--about", g,
		"--class", "spec_underspecification", "--problem", "The gap's acceptance check names no observable outcome.",
		"--fix", "State a check that can fail.", "--check-kind", "document", "--check", "the check names an observable outcome",
		"--reason", "fuzz: the subject's check, raised on " + g,
		"--severity", "low", "--likelihood", "low", "--impact", "low", "--complexity", "low"})...)
	g2 := gapIDOf(out)
	if err != nil || g2 == "" {
		return
	}
	// THE AMEND IS THE MINTER'S ANSWER ON G2 (§III.B0's gap row): it restates G's wording and names G2.
	if !r.askSubjectAct(seatID, &subjectAct{minter: minter, verb: "amend", g: g, g2: g2}) {
		return
	}
	r.mu.Lock()
	r.staleOnSubject = true
	r.mu.Unlock()
	r.admitFresh(g2, "regrade", "--seat-id", seatID, "--id", g2, "--complexity", "medium", "--reason", "regrade-basis-for-"+g2)
	// WITH THE AMEND, THE MINTER'S REGRADE of G naming G2 is the author's other answer there.
	r.askSubjectAct(seatID, &subjectAct{minter: minter, verb: "regrade", g: g, g2: g2})
}

// sitsNow reports whether a dispatch of seat is open.
func (r *runner) sitsNow(seat string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.unreturned[seat] > 0
}

// subjectActWait bounds a lens's wait for the minter sitting beside it (askSubjectAct).
const subjectActWait = 90 * time.Second

// askSubjectAct posts a for its minter's sitting to record (serveSubjectActs) and waits until that sitting
// has, or has returned: it reports whether the act landed. It serves what is asked of seatID while it
// waits, so two lenses asking each other wait on neither.
func (r *runner) askSubjectAct(seatID string, a *subjectAct) bool {
	a.done = make(chan struct{})
	r.mu.Lock()
	r.subjectActs = append(r.subjectActs, a)
	r.mu.Unlock()
	for deadline := time.Now().Add(subjectActWait); ; {
		select {
		case <-a.done:
			return a.landed
		case <-time.After(20 * time.Millisecond):
		}
		r.serveSubjectActs(seatID)
		if !r.sitsNow(a.minter) || time.Now().After(deadline) {
			// WITHDRAWN UNDER THE LOCK: an act the minter has already taken up is waited out.
			r.mu.Lock()
			at := slices.Index(r.subjectActs, a)
			if at >= 0 {
				r.subjectActs = slices.Delete(r.subjectActs, at, at+1)
			}
			r.mu.Unlock()
			if at >= 0 {
				return false
			}
			<-a.done
			return a.landed
		}
	}
}

// serveSubjectActs records, in seatID's own sitting, each act asked of it: its amend or its regrade of its
// gap, naming the gap about it. Each outcome is the draw's: the gap may have been docketed or closed since,
// or amended already this sitting.
func (r *runner) serveSubjectActs(seatID string) {
	for {
		r.mu.Lock()
		at := slices.IndexFunc(r.subjectActs, func(a *subjectAct) bool { return a.minter == seatID })
		var a *subjectAct
		if at >= 0 {
			a = r.subjectActs[at]
			r.subjectActs = slices.Delete(r.subjectActs, at, at+1)
		}
		r.mu.Unlock()
		if a == nil {
			return
		}
		args := []string{a.verb, "--seat-id", seatID, "--id", a.g, "--answers", a.g2}
		if a.verb == "amend" {
			// A SEAT RECORDS ONE AMEND OF A GAP A SITTING, so this one carries every wording flag it answers with.
			args = append(args, "--acceptance-check", "fuzz: the check for "+a.g+", restated beside "+a.g2,
				"--problem", "The sentence overstates what its source supports.", "--required-fix", "State only what the source supports.",
				"--reason", "amend-basis-for-"+a.g)
		} else {
			args = append(args, "--complexity", "medium", "--reason", "regrade-answers-"+a.g2)
		}
		a.landed = r.drawnFresh(a.g, args...)
		noteEither(args, "the minter's "+a.verb+" answering a gap on its gap, in the stale drive", a.landed)
		close(a.done)
	}
}

// drawnFresh is admitFresh for an act whose outcome is the draw's: a stale refusal that moved the
// seat's read point is recorded again, as admitFresh records it; any other refusal is the record's
// call, reported, never the run's failure.
func (r *runner) drawnFresh(gapID string, args ...string) bool {
	seatID := seatOfArgs(args)
	for {
		before := r.readPointOf(seatID, gapID)
		out, err := r.exec(withJSON(args)...)
		if err == nil {
			return true
		}
		if env, ok := refusalEnvelopeIn(out); !ok || env.Code != string(feov.Conflict) || !r.staleMoved(seatID, gapID, before) {
			return false
		}
	}
}
