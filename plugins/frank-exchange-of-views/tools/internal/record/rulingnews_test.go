package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B10, gapNewsOf: each bench ruling is an item on a material gap in its own word, never a remand's, and
// none on a gap that is not material.
func TestABenchRulingIsNewsInItsOwnWord(t *testing.T) {
	impasse, movement, proposal := recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL
	for _, c := range []struct {
		name   string
		cause  recordpb.DocketingCause
		answer func(*recordpb.DocketRuling)
		want   string
	}{
		{"a remand", impasse, func(d *recordpb.DocketRuling) {
			d.Disposition, d.Direction = recordpb.Disposition_DISPOSITION_REMANDED.Enum(), proto.String("once more")
		}, "the bench's remand of G in K"},
		{"a side at impasse", impasse, func(d *recordpb.DocketRuling) {
			d.SidedWith, d.Disposition, d.Final = recordpb.SidedWith_SIDED_WITH_AUTHOR.Enum(), recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(), proto.Bool(true)
		}, "the bench's ruling not_a_defect on G in K"},
		{"grades kept", movement, func(d *recordpb.DocketRuling) { d.MovedGrades = recordpb.MovedGrades_MOVED_GRADES_KEPT.Enum() },
			"the bench's keeping of G's moved grades on K"},
		{"grades restored", movement, func(d *recordpb.DocketRuling) { d.MovedGrades = recordpb.MovedGrades_MOVED_GRADES_RESTORED.Enum() },
			"the bench's restore of G's moved grades on K"},
		{"the proposal applied", proposal, func(d *recordpb.DocketRuling) { d.SidedWith = recordpb.SidedWith_SIDED_WITH_AUTHOR.Enum() },
			"the bench's regrade of G on M"},
		{"the proposal ruled against", proposal, func(d *recordpb.DocketRuling) { d.SidedWith = recordpb.SidedWith_SIDED_WITH_RAISER.Enum() },
			"the bench's ruling against the regrade M proposed on G"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRawRecord(t)
			r.mint("G")
			motion := ""
			if c.cause == proposal {
				motion = "M"
				r.propose(motion, "G")
			}
			r.docket("K", "G", c.cause, motion)
			if err := r.add(benchSeat, ruling("K", motion, c.answer)); err != nil {
				t.Fatal(err)
			}
			evs, win, err := eventsAt(r.db)
			if err != nil {
				t.Fatal(err)
			}
			for _, material := range []bool{true, false} {
				var got []string
				for _, n := range gapNewsOf(evs, win.IDs(evs), win, []blockerGap{{id: "G", minter: evLens, material: material}}) {
					got = append(got, n.item)
				}
				if material && (len(got) != 1 || got[0] != c.want) {
					t.Errorf("news of the material gap %q, want %q", got, c.want)
				}
				if !material && len(got) != 0 {
					t.Errorf("news of a gap not material %q, want none", got)
				}
			}
		})
	}
}

// T-B10, the inquiry's check (Docketing.movesGap): a bench ruling that closes a gap about an inquiry or
// restores its grades puts the inquiry's check in question, and one that keeps the moved grades does not.
// T-B23: a standing docketing, ruled or not, owes the bench no petition or position hearing.
func TestABenchRulingMovesTheInquiryItsGapIsAbout(t *testing.T) {
	for _, c := range []struct {
		name   string
		cause  recordpb.DocketingCause
		answer func(*recordpb.DocketRuling)
		moves  bool
	}{
		{"a side at impasse", recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, func(d *recordpb.DocketRuling) {
			d.SidedWith, d.Disposition, d.Final = recordpb.SidedWith_SIDED_WITH_AUTHOR.Enum(), recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(), proto.Bool(true)
		}, true},
		{"grades restored", recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, func(d *recordpb.DocketRuling) { d.MovedGrades = recordpb.MovedGrades_MOVED_GRADES_RESTORED.Enum() }, true},
		{"grades kept", recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, func(d *recordpb.DocketRuling) { d.MovedGrades = recordpb.MovedGrades_MOVED_GRADES_KEPT.Enum() }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRawRecord(t)
			r.must("blue-respond", &recordpb.Inquiry{InquiryId: proto.String("Q-1"), Question: proto.String("q?"), Status: recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED.Enum()})
			m := rawMint("G")
			m.AboutKind, m.AboutRef = recordpb.AboutKind_ABOUT_KIND_INQUIRY.Enum(), proto.String("Q-1")
			r.must(evLens, m)
			r.docket("K", "G", c.cause, "")
			cause := func() (int64, int64) {
				evs, win, err := eventsAt(r.db)
				if err != nil {
					t.Fatal(err)
				}
				ids := win.IDs(evs)
				js := inquiryJudgementsOf(evs, ids, win, nil)
				if len(js) != 1 {
					t.Fatalf("inquiry judgements %+v, want Q-1's", js)
				}
				if owed := benchOwedOf(evs, ids, win); len(owed) != 0 {
					t.Errorf("the docketing owes hearings %v, want none", owed)
				}
				return js[0].cause, ids[len(ids)-1]
			}
			before, _ := cause()
			if err := r.add(benchSeat, ruling("K", "", c.answer)); err != nil {
				t.Fatal(err)
			}
			after, last := cause()
			if c.moves && after != last {
				t.Errorf("the inquiry's cause is event %d, want the ruling's %d", after, last)
			}
			if !c.moves && after != before {
				t.Errorf("the inquiry's cause moved from %d to %d", before, after)
			}
		})
	}
}
