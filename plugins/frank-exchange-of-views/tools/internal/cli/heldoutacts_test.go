package cli

import (
	"regexp"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B37: blue held out records no fate and no retire: in the epoch that holds it out its inquiry proposal,
// its fate and its retire are refused as its edit is, and in an earlier epoch each lands.
func TestHeldOutBlueRecordsNoFateAndNoRetire(t *testing.T) {
	for _, c := range []struct {
		epoch int
		lands bool
	}{{3, true}, {5, false}} {
		runDir := acceptRun(t)
		q := regexp.MustCompile(`Q-[0-9a-f]{8}`).FindString(asSeat(t, runDir, blueSeat, "inquiry", "propose", "--question", "whether costs fall"))
		asSeat(t, runDir, blueSeat, "cite", "--quote", acceptS+".", "--url", "https://costs/1", "--title", "Source")
		cited := lastBody(t, runDir, &recordpb.Cite{}).GetLabel()
		setEpochLimit(t, runDir, 6)
		for range c.epoch {
			asSeat(t, runDir, "red-chair", "register")
		}
		asSeat(t, runDir, blueSeat, "register")
		for name, args := range map[string][]string{
			"an inquiry": {"inquiry", "propose", "--question", "whether prices fall"},
			"a fate":     {"inquiry", "record", "--id", q, "--as", "underway", "--reason", "taken up"},
			"a retire":   {"retire", "--anchor", cited, "--reason", "the source says otherwise"},
		} {
			out, err := runAt(t, append(args, "--run", runDir, "--seat-id", blueSeat)...)
			if !c.lands {
				heldRefusal(t, name+" in the held-out epoch", out, err, "no lens sits after this sitting", "Nothing was recorded")
			} else if err != nil {
				t.Errorf("%s at epoch %d: %v\n%s", name, c.epoch, err, out)
			}
		}
	}
}
