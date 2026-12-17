package cli

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// THE WRITE REFUSES A RETIRE THAT TAKES WHAT WAS NOT STATED, whatever writes it: where the raiser stated
// none, and where the retire takes another anchor than the one the gap is about. The stated retire lands.
func TestTheWriteTakesOnlyTheStatedRetire(t *testing.T) {
	for _, c := range []struct {
		name  string
		cause recordpb.DocketingCause
		state []string
		other bool
		want  string
	}{
		{"the stated retire", recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, []string{"--retire"}, false, ""},
		{"no statement", recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, nil, false, "states none"},
		{"another anchor", recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, []string{"--retire"}, true, "states none"},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir := acceptRun(t)
			cite := func(quote string) string {
				if out, err := run(t, "cite", "--run", runDir, "--seat-id", blueSeat, "--quote", quote, "--url", "https://costs/1", "--title", "Source"); err != nil {
					t.Fatalf("blue's cite: %v %s", err, out)
				}
				return lastBody(t, runDir, &recordpb.Cite{}).GetLabel()
			}
			id := cite(acceptS + ".")
			out, err := runMint(t, aboutMintArgs(runDir, lensSeat, barClass, "anchor", id)...)
			gap := gapID(out)
			if err != nil {
				t.Fatalf("the lens's gap about %s: %v %s", id, err, out)
			}
			docketNow(t, runDir, gap, c.cause, "")
			if c.state != nil {
				if out, err := redStates(t, runDir, gap, c.state...); err != nil {
					t.Fatalf("the raiser's statement: %v %s", err, out)
				}
			}
			r := &recordpb.Retire{Claim: proto.String(acceptS + "."), Anchors: []string{id}, Answers: proto.String(gap), Accepted: proto.Bool(true), Reason: proto.String("red is right")}
			if c.other {
				r.Anchors = []string{cite("Volume recovered later.")}
			}
			_, err = record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: blueSeat}, r)
			if (err == nil) != (c.want == "") || err != nil && !strings.Contains(err.Error(), c.want) {
				t.Errorf("the accepting retire = %v, want %q", err, c.want)
			}
		})
	}
}
