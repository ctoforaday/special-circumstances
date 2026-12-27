package record

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// queued is the gaps seatID's queue readies it on, in queue order, and whether each open row says it is
// the seat's turn and that it has acted.
func queued(t *testing.T, run Run, role, seatID string) (ids string, rows map[string]WorkGapJSON) {
	t.Helper()
	w, err := WorkOfSeat(run, role, seatID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range QueueOf(w) {
		if e.Kind == ItemReaudit {
			out = append(out, e.Subject.ID)
		}
	}
	rows = map[string]WorkGapJSON{}
	for _, g := range w.Open {
		rows[g.ID] = g
	}
	return strings.Join(out, ","), rows
}

// AN AUTHOR'S QUEUE MOVES ON WHEN IT ACTS ON A GAP. Blue is handed its gaps one at a time and told to
// read no list for the next, and a gap its dispatch engages it on stays its turn for the whole sitting:
// so the gap leaves its queue with blue's first act on it, and the gaps it has not acted on stay queued.
// A proposal takes its gap off the list whole. An act that names no gap moves nothing.
func TestAnAuthorsQueueMovesOnWhenItActsOnAGap(t *testing.T) {
	const second = "G-0a000005"
	begin := func(t *testing.T) (*stage, Run) {
		t.Helper()
		b := newStage(t).cast(engLens, engOther, "red-chair", blueSeatID, "judge").ingest().
			bracket(engLens, "lens-0").mint(engLens, engCarried, "high").mint(engLens, second, "high").stop("lens-0").
			bracket("red-chair", "chair-a").dispatch(2, blueSeatID, engCarried, second).stop("chair-a").
			bracket(blueSeatID, "blue-a")
		return b, b.seed()
	}
	both := engCarried + "," + second
	for name, c := range map[string]struct {
		act  func(b *stage) *stage
		want string
	}{
		"an edit answering it":               {func(b *stage) *stage { return b.edit(engCarried, "report", "reports") }, second},
		"a computation placed as its answer": {func(b *stage) *stage { return b.blueComputes(engCarried) }, second},
		"a proposal on it":                   {func(b *stage) *stage { return b.add(blueSeatID, docketMotion("M-0a000001", engCarried)) }, second},
		"an edit answering no gap": {func(b *stage) *stage {
			return b.add(blueSeatID, &recordpb.BlueEdit{Old: proto.String("report"), New: proto.String("reports"), EditKey: proto.String("E1")})
		}, both},
	} {
		t.Run(name, func(t *testing.T) {
			b, run := begin(t)
			if got, _ := queued(t, run, "blue", blueSeatID); got != both {
				t.Fatalf("at its dispatch blue's queue holds %s, want both gaps", got)
			}
			recordtest.Seed(t, run.Dir(), c.act(b.more()).evs...)
			got, rows := queued(t, run, "blue", blueSeatID)
			if got != c.want {
				t.Errorf("after the act blue's queue holds %q, want %s", got, c.want)
			}
			row, listed := rows[engCarried]
			if proposed := name == "a proposal on it"; listed == proposed {
				t.Fatalf("%s is on blue's list: %v", engCarried, listed)
			} else if proposed {
				return
			}
			if !row.YourTurn {
				t.Errorf("%s stopped being blue's turn in the sitting engaged on it", engCarried)
			}
			if acted := c.want == second; row.ActedOn != acted {
				t.Errorf("%s says acted_on %v, want %v", engCarried, row.ActedOn, acted)
			}
		})
	}

	// A SITTING THAT FAILED AFTER ITS FIRST ANSWER is retried for the same dispatch row: the fresh seat is
	// handed what is left, not the gap the first one answered.
	t.Run("the retried sitting", func(t *testing.T) {
		b, run := begin(t)
		again := b.more().edit(engCarried, "report", "reports").fails("blue-a").bracket(blueSeatID, "blue-b")
		recordtest.Seed(t, run.Dir(), again.evs...)
		if got, _ := queued(t, run, "blue", blueSeatID); got != second {
			t.Errorf("the retried sitting's queue holds %q, want %s", got, second)
		}
	})

	// THE NEXT DISPATCH ON THE SAME GAP QUEUES IT AGAIN: the act was the last sitting's.
	t.Run("the next dispatch", func(t *testing.T) {
		b, run := begin(t)
		next := b.more().edit(engCarried, "report", "reports").stop("blue-a").
			bracket(engLens, "lens-1").regrade(engLens, engCarried, "high").stop("lens-1").
			bracket("red-chair", "chair-b").dispatch(2, blueSeatID, engCarried, second).stop("chair-b").
			bracket(blueSeatID, "blue-b")
		recordtest.Seed(t, run.Dir(), next.evs...)
		if got, rows := queued(t, run, "blue", blueSeatID); got != both {
			t.Errorf("at the next dispatch blue's queue holds %q with acted_on %v, want both gaps, unacted", got, rows[engCarried].ActedOn)
		}
	})

	// A LENS IS THE AUTHOR OF A GAP ABOUT ITS OWN GAP, and its queue moves on the same way.
	t.Run("a lens that answers a gap on its gap", func(t *testing.T) {
		b := authorStage(t).register("red-chair").dispatch(2, evLens, "G2").register(evLens)
		run := b.seed()
		if got, _ := queued(t, run, "lens", evLens); got != "G2" {
			t.Fatalf("the author's queue holds %q, want G2", got)
		}
		recordtest.Seed(t, run.Dir(), b.more().add(evLens, &recordpb.Regrade{GapId: proto.String("G1"), Answers: proto.String("G2"),
			Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("b")}).evs...)
		if got, _ := queued(t, run, "lens", evLens); got != "" {
			t.Errorf("after its answer the author's queue holds %q, want nothing", got)
		}
	})
}
