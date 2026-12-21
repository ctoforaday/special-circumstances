package chair

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/enumhelp"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/flags"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// spot-check: name a stale area judged before a PASS with the bearing of each change behind its pin, and
// the archived closures re-verified. The write stamps what changed behind the pin
// (record.stampSpotCheckChanges), holds the bearings to one for each change (record.judgeSpotCheck),
// and the verb prints both back; the chair's prose is its judgement of those changes, never their count.
//
// A none bearing leaves the lens retired and the change is served to nobody again. A re_ready bearing
// makes the lens owe the change until a delivery brings it (record.areaDebtsOf), so a lens sits before
// the PASS does.
//
// It is owed before a PASS and at no other time: the PASS gate refuses a verdict while a stale area
// stands — a retired lens's area holding changes no spot-check has borne (record.BlockerStaleArea).
// A spot-check bears an area's changes once, whichever sitting filed it, and a sitting records one for
// each stale area. The archived closures
// it names are the chair's sample of a closure index that is only as good as the last time anyone
// looked.
func newSpotCheck() *cobra.Command {
	ids := flags.IDList(flags.GapID)
	var areas flags.CSV
	var bearing *flags.CSV

	c := seat.New("spot-check", spotCheckResult{}, func(s seat.Context, cmd *cobra.Command) (seat.Result, error) {
		// THE CHANNEL, NOT THE FLAG. seat.Reason is the one resolver: it refuses a read of a
		// channel the verb never registered and trims what a captured heredoc leaves behind.
		// Reading the flag directly skips both — this verb once shipped doing exactly that, with
		// no file form at all while every other verb had one.
		why, err := seat.Reason(cmd)
		if err != nil {
			return nil, err
		}
		body := &recordpb.SpotCheck{
			Ids:    ids.Value(),
			Areas:  areas.Value(),
			Reason: proto.String(why),
		}
		for _, w := range bearing.Value() {
			// The flag refused every word outside the set at parse.
			b, ok := record.ChangeBearingOf(w)
			if !ok {
				return nil, feov.Errorf(feov.Validation, "--bearing admitted %q, which is no bearing", w)
			}
			body.Bearings = append(body.Bearings, b)
		}
		if _, err := record.Append(s.Identity(), body); err != nil {
			return nil, err
		}
		// THE ECHO IS THE STAMP. The write put the area's pin and the changes behind it on the body; the
		// chair is told what the record holds there, beside the bearing it gave each, so a word given to
		// the wrong change is seen here.
		return spotCheckResultOf(body), nil
	})

	c.Flags().Var(ids, flags.IDs, "comma-separated gap ids (G-…) of the closed gaps whose closures you re-verified this sitting")
	c.Flags().Var(&areas, flags.Areas, "one lens seat from the plan's stale_areas: the area whose changes you judged this sitting, with --bearing giving one bearing for each. A PASS is refused while a stale area holds a change you have not borne; what you found goes in --reason")
	bearing = enumhelp.List(c, flags.Bearing, record.MustEnum("spot_check", "bearings"), "what each change behind the named area's pin bears on for its lens: one value for each change your delivery numbered, in that order, separated by commas")
	// ONE PROSE CHANNEL, ALWAYS REQUIRED: what the spot-check found, or why it names nothing — the
	// board says how much the archive held, and the reason says why none of it was re-read.
	// REQUIRED, THROUGH EITHER SPELLING, and stated once by the channel itself rather than by a
	// group this verb has to remember to declare. MarkFlagRequired names one flag and would refuse
	// the file form, which is what the hand-registered --reason here used to do.
	seat.ProseRequired(c)
	// The verb's name is not its event's word, so the event is declared.
	seat.Records(c, "spot_check")
	return c
}

type spotCheckResult struct {
	Areas   []spotCheckAreaJSON `json:"areas"`
	Sampled []string            `json:"sampled"`
}

// spotCheckAreaJSON is one area as the write stamped it: the pin, and the event id of each change borne
// behind it, with their count and the bearing the chair gave each, in the same order.
type spotCheckAreaJSON struct {
	SeatID   string   `json:"seat_id"`
	Pin      int64    `json:"pin"`
	Count    int      `json:"count"`
	Changes  []int64  `json:"changes"`
	Bearings []string `json:"bearings"`

	area record.SpotCheckArea
}

// spotCheckResultOf is the echo of a written spot-check, read off the body the write stamped.
func spotCheckResultOf(body *recordpb.SpotCheck) spotCheckResult {
	r := spotCheckResult{Sampled: body.GetIds()}
	for _, a := range record.SpotCheckAreasOf(body) {
		j := spotCheckAreaJSON{SeatID: a.SeatID, Pin: a.Pin, Count: len(a.Changes), Changes: a.Changes, Bearings: []string{}, area: a}
		for _, b := range a.Bearings {
			j.Bearings = append(j.Bearings, recordpb.Word(b))
		}
		r.Areas = append(r.Areas, j)
	}
	return r
}

// Human states the act the chair recorded, what the record holds behind the area's pin and, where a
// re_ready bearing readied the lens, the one thing left to do about it; nothing else about the board. A spot-check names what the chair chose to name, so a call naming no
// closure says the chair named none — the archive may hold closures it did not re-read, and the
// board, not this line, says how many.
func (r spotCheckResult) Human() string {
	var named []string
	if len(r.Areas) > 0 {
		areas := make([]record.SpotCheckArea, 0, len(r.Areas))
		for _, a := range r.Areas {
			areas = append(areas, a.area)
		}
		named = append(named, "read stale area(s) "+record.DescribeAreas(areas))
	}
	if len(r.Sampled) > 0 {
		named = append(named, "re-verified "+strings.Join(r.Sampled, ", "))
	} else {
		named = append(named, "named no archived closure")
	}
	said := "spot-check recorded with its reason: " + strings.Join(named, "; ")
	for _, a := range r.Areas {
		if slices.Contains(a.area.Bearings, recordpb.ChangeBearing_CHANGE_BEARING_RE_READY) {
			said += "\n" + a.SeatID + " is ready again, and the PASS waits for its next delivery: ask the record who sits before you return your envelope, so your plan sends for it"
		}
	}
	return said
}
