package record

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A REMOVAL REACHES EVERY GAP ABOUT ITS ANCHOR BUT THE ONE IT ANSWERS (WindowIndex.Reaches; T-B45). Blue
// retires — or cuts the sentence holding — K-x, naming G0, while G0 and G1 are both about K-x: on G0 the
// act is blue's answer, and on G1 it is a change to what G1 is about, its lens's turn, which names the
// gap the act answered. Before R24 the reach set held G0 too, so G0's lens read blue's answer as "naming
// no gap — … not blue's answer", and G1's item said "naming no gap" of an act that named G0.
func TestARemovalAnsweringAGapIsItsAnswerAndTheTurnOnEveryOther(t *testing.T) {
	for _, c := range []struct {
		name    string
		removal proto.Message
		took    string
	}{
		{"a retire", &recordpb.Retire{Claim: proto.String("the claim K-x backs"), Reason: proto.String("it does not hold"), Anchors: []string{"K-x"}, Answers: proto.String("G0")},
			"gap G1: blue retired K-x, which G1 is about"},
		{"a cut", &recordpb.BlueEdit{Old: proto.String("the sentence K-x backs."), New: proto.String(""), Text: proto.String("it does not hold"),
			EditKey: proto.String("E-cut-G0"), RemovedAnchors: []string{"K-x"}, Answers: proto.String("G0")},
			"gap G1: blue's edit cut the sentence holding K-x, which G1 is about"},
	} {
		t.Run(c.name, func(t *testing.T) {
			run := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingestCited().
				register("red-chair").dispatch(2, evLens).registerAs(evLens, "lens-mints").served(evLens, 2).
				computation("K-x", "s1").mintAbout(evLens, "G1", recordpb.CheckKind_CHECK_KIND_COMPUTATION, "K-x").
				mintAbout(evLens, "G0", recordpb.CheckKind_CHECK_KIND_DOCUMENT, "K-x").stop("lens-mints").register("red-chair").
				dispatch(2, "blue-respond", "G0").registerAs("blue-respond", "blue-answers").add("blue-respond", c.removal).stop("blue-answers").
				register("red-chair").seed()
			lens := sittingOfRunT(t, run, "lens", evLens)
			if !listsItem(lens, "gap G0 has been ANSWERED by a change to the report") || listsItem(lens, "gap G0: blue") {
				t.Errorf("G0's item must be blue's answer, not a change to what G0 is about: %+v", lens.Open)
			}
			if !listsItem(lens, c.took) || !listsItem(lens, "naming gap G0 — a change to what the gap is about") || listsItem(lens, "naming no gap") {
				t.Errorf("G1's item must name the act as %q and the gap it answered, G0: %+v", c.took, lens.Open)
			}
			fam, err := MergedEvents(run)
			if err != nil {
				t.Fatal(err)
			}
			ids := fam.At.IDs(fam.Events)
			for i, e := range fam.Events {
				for _, r := range fam.At.Reaches(e) {
					if r.gap == "G0" {
						t.Errorf("event %d reaches G0, the gap it answers: %+v", ids[i], r)
					}
				}
			}
			owes := lensOwesOf(fam.Events, ids, fam.At, sittingAnswersT(t, run), []blockerGap{{id: "G0", minter: evLens}, {id: "G1", minter: evLens}}, nil)
			if !slices.Contains(owes[evLens], "blue's answer to G0") || slices.ContainsFunc(owes[evLens], func(s string) bool { return strings.Contains(s, "which G0 is about") }) {
				t.Errorf("the lens owes %q: G0's item is blue's answer, and no reach of G0", owes[evLens])
			}
		})
	}
}

// A SEAT IS NAMED BY ITS ROLE (seatName): every blue seat — the responding one, the synthesizer, the
// frontier and each lane — is blue; the bench is the bench, which every sentence that names its act says
// ("the bench's retire", "the bench retired"); any other seat, a lens or the chair, by its id.
func TestASeatIsNamedByItsRole(t *testing.T) {
	for seat, want := range map[string]string{
		"blue-respond": "blue", "blue-synthesize": "blue", "frontier": "blue", "blue-lane-2": "blue",
		"judge": "the bench", evLens: evLens, "red-chair": "red-chair", "blue-lane-02": "blue-lane-02",
	} {
		if got := seatName(seat); got != want {
			t.Errorf("seatName(%q) = %q, want %q", seat, got, want)
		}
	}
	r := reaching{gap: "G1", anchor: "K-x", by: RemovedByRetire, seat: "blue-lane-3"}
	if got := r.news(); got != "blue's retire of K-x" {
		t.Errorf("a lane's retire reads %q", got)
	}
	r.seat = "judge"
	if got := r.took(); got != "the bench retired K-x" {
		t.Errorf("the bench's retire reads %q", got)
	}
}
