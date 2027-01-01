// Package seatclass recovers a seat's identity from the head of the prompt the engine gave
// it, and maps each seat to its tier CLASS (bulk / judgment). ONE table — it began as a Go port
// of seat-classify.mjs, which itself existed because two JS copies of this classifier had drifted
// (cost-audit lacked the terminal-disposition case, misattributing that seat's spend).
//
// seat-classify.mjs is DELETED (#121 slice 5): this is the SOLE canonical seat→class map.
// debate.js reads each seat's class from its generated seat block, which devcmd/enginegen writes
// from this map, and integration/surface's
// TestEveryDispatchSeatsItsSeatUnderItsOwnConfigurationAndTier RUNS the script to every agent()
// call and holds the model each dispatch carried to the class ClassOf reports for the seat its
// prompt names.
package seatclass

import "strings"

// Classification is the seat a transcript head resolves to.
type Classification struct {
	Seat string
	// THERE IS NO ROUND HERE (plans/roundless.md §III.A.2). A seat's epoch and sitting are the
	// record's — stamped on each row at the write (events.sitting, events.epoch) — and a fact
	// recovered from prompt wording that the record already holds is a second answer that can
	// disagree with it. The head names the SEAT only.
}

// A seat is identified by the opening text of its prompt, so this table is coupled to
// debate.js's prompt wording — and bound to it: heads_bind_test.go classifies every rendered
// prompt golden the simulator keeps and demands the seat in the golden's name. The needles are
// tried in order, so a more specific head is listed before one that could sit in its preamble.
//
// ARCHIVED heads stay. A class read is a read of history as often as of a live run — cost and
// the dashboard read transcripts from run-archive/ — and an archived transcript carries the
// heading the engine wrote when it ran. The two generations cannot collide.
var needles = []struct {
	needle string
	seat   string
}{
	// The live heads, the same in both engines (debate.js: lensPrompt, chairPrompt, bluePrompt,
	// benchPrompt, synthesis, the lanes, the frontier; debate.py's prompts, which devcmd/enginegen's
	// test classifies). The bench's five sittings all head `Adjudication` or their own text and
	// all resolve to `judge`: WHICH of the five a sitting was is the register's `occasion`, off the
	// record, and is no longer recovered from prompt wording here.
	{"Red lens sitting, area", "red-lens"},
	{"Red chair, on the question", "red-chair"},
	{"Blue response, on the question", "blue-respond"},
	// THE BENCH'S FIVE HEADS ALL NAME ONE SEAT. They used to resolve to four different values —
	// `judge`, `judge-terminal`, `judge-petition`, `assemble` — which made this table answer two
	// questions at once: WHO sat, and WHAT they were asked. The second is the register's
	// `occasion` now, off the record, so these four rows agree on the seat and say nothing about
	// the sitting.
	//
	// They cannot be dropped: a head that matches nothing is `other`, and cost.go reports an
	// `other` seat as a tier it could NOT check — so deleting them would turn three of the
	// bench's five sittings into an unexplained warning on every run.
	{"Adjudication, on the question", "judge"},
	{"Terminal disposition", "judge"},
	{"Petition sitting", "judge"},
	{"Position sitting", "judge"},
	{"Final assembly", "judge"},
	{"Blue synthesis", "blue-synthesize"},
	{"Blue lane", "blue-lane"},
	{"Research debate opening, on the question", "frontier"},
	// The heads whose prompts carried the question themselves, and the words that named the opening's,
	// kept for the archive.
	{"Red chair, topic", "red-chair"},
	{"Blue response, topic", "blue-respond"},
	{"Adjudication, topic", "judge"},
	{"frontier hypotheses", "frontier"},
	// The heads the epoch-shaped engine wrote, kept for the archive.
	{"Red audit, round", "red-lens"},
	{"Red chair, round", "red-chair"},
	{"Blue response, round", "blue-respond"},
	{"Adjudication, round", "judge"},
	{"Terminal dispute disposition", "judge"},
}

// ClassifySeat resolves a prompt head to its seat. An unrecognized head is `other` —
// a visible bucket, never folded away, so a prompt-wording drift is spottable.
func ClassifySeat(head string) Classification {
	for _, n := range needles {
		if strings.Contains(head, n.needle) {
			return Classification{Seat: n.seat}
		}
	}
	return Classification{Seat: "other"}
}

// KnownSeats is every seat this table can name (each once, plus "other") — so a test can assert
// the consumers agree on the full set, not only the cases someone checked.
func KnownSeats() []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(needles)+1)
	for _, n := range needles {
		if !seen[n.seat] {
			seen[n.seat] = true
			out = append(out, n.seat)
		}
	}
	return append(out, "other")
}

// SeatClass is the ONE seat→tier-class map. debate.js dispatches each seat as bulk or
// judgment; the tier guard needs that split as data. bulk = high-volume seats (lenses, lanes,
// responses, frontier); judgment = reasoning seats (synthesis, merge, the bench, assembly).
var SeatClass = map[string]string{
	"frontier":        "bulk",
	"blue-lane":       "bulk",
	"red-lens":        "bulk",
	"blue-respond":    "bulk",
	"blue-synthesize": "judgment",
	"red-chair":       "judgment",
	"judge":           "judgment",
}

// ClassOf returns a seat's tier class, or "" for other/unknown seats (not tier-bound).
func ClassOf(seat string) string { return SeatClass[seat] }
