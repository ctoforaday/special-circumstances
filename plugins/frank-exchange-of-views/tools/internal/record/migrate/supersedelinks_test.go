package migrate_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migrate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

const (
	linkLens  = "red-lens-evidence"
	linkFirst = "G-000000a1"
	linkNext  = "G-000000b2"
	linkLast  = "G-000000c3"
)

// linkMint is an archived mint of gap over ancestor ("" for none), with the fields in over replacing its own.
func linkMint(gap, ancestor string, over map[string]any) map[string]any {
	m := map[string]any{"gap_id": gap, "class": "spec_underspecification", "problem": "the claim outruns " + map[string]string{linkFirst: "its source", linkNext: "its one source", linkLast: "the survey"}[gap] + " here", "required_fix": "the fix", "acceptance_check": "the check",
		"check_kind": "document", "about_kind": "section", "about_ref": "Findings", "severity": "medium", "likelihood": "medium", "impact": "medium", "complexity_cost": "low"}
	if ancestor != "" {
		m["supersedes"] = ancestor
	}
	maps.Copy(m, over)
	return m
}

func linkStream() *oldStream {
	o := &oldStream{}
	o.add(linkLens, "register", linkLens+":register:#1", map[string]any{"agent_id": "e1"})
	o.add("red-lens-logic", "register", "red-lens-logic:register:#1", map[string]any{"agent_id": "l1"})
	return o
}

// A LINK IS AN AMEND WHERE THE SEAT RESTATED ITS OWN OPEN GAP, AND ITS OWN GAP OTHERWISE (Translation 7).
// Each case is one source stream: the ancestor, what befell it, and the successor; the successor across
// seats, or with a fixed field moved, stands as its own gap, and an amended
// one regrades exactly where a grade it states differs.
func TestEachSupersedeLinkIsClassifiedByItsOwnConjunct(t *testing.T) {
	for _, c := range []struct {
		name     string
		ancestor map[string]any
		seat     string
		over     map[string]any
		outcome  string
		moved    string
		regraded bool
	}{
		{name: "the seat's own open gap restated", outcome: "amended"},
		{name: "a grade moved", over: map[string]any{"severity": "high"}, outcome: "amended", regraded: true},
		{name: "another seat's gap", seat: "red-lens-logic", outcome: "cross_seat"},
		{name: "another class", over: map[string]any{"class": "unsourced_claim"}, outcome: "moved_field", moved: "class"},
		{name: "another section", over: map[string]any{"about_ref": "Method"}, outcome: "moved_field", moved: "about"},
		{name: "another location", ancestor: map[string]any{"location": "The sentence holds."}, over: map[string]any{"location": "Another sentence."}, outcome: "moved_field", moved: "location"},
		{name: "the location with the ancestor's token in it", ancestor: map[string]any{"location": "The sentence holds."},
			over: map[string]any{"location": "The sentence holds" + anchor.Token(linkFirst) + "."}, outcome: "amended"},
		{name: "another check kind", ancestor: map[string]any{"location": "The sentence holds.", "check_kind": "document"},
			over: map[string]any{"location": "The sentence holds.", "check_kind": "source"}, outcome: "moved_field", moved: "check_kind"},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := linkStream()
			anc := linkMint(linkFirst, "", c.ancestor)
			over := linkMint(linkNext, linkFirst, c.over)
			if c.ancestor["location"] != nil {
				for _, m := range []map[string]any{anc, over} {
					delete(m, "about_kind")
					delete(m, "about_ref")
				}
			}
			o.add(linkLens, "mint", linkLens+":mint:1", anc)
			seat := linkLens
			if c.seat != "" {
				seat = c.seat
			}
			o.add(seat, "mint", seat+":mint:2", over)
			res, dst := replaySlice(t, o.evs, migrate.Options{})
			if len(res.Refusals) != 0 || len(res.SupersedeLinks) != 1 {
				t.Fatalf("refusals %+v, links %+v; want none and one", res.Refusals, res.SupersedeLinks)
			}
			l := res.SupersedeLinks[0]
			if l.Outcome != c.outcome || strings.Join(l.Moved, ",") != c.moved || l.Regraded != c.regraded {
				t.Errorf("the link = %+v, want %s, moved %q, regraded %v", l, c.outcome, c.moved, c.regraded)
			}
			minted := mintedIn(t, dst)
			if own := slices.Contains(minted, linkNext); own != (c.outcome != "amended") {
				t.Errorf("the migrated mints are %v; the successor a gap of its own = %v", minted, own)
			}
		})
	}
}

func mintedIn(t *testing.T, run record.Run) []string {
	t.Helper()
	m, err := record.MergedEvents(run)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range m.Events {
		if b, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
			out = append(out, b.GetGapId())
		}
	}
	return out
}

// EVERY LATER REFERENCE TO A CHAIN'S SUCCESSOR IS THE FIRST GAP'S: an id field, a link naming it, a token
// in a seat's words. The close the seat filed on the gap it had superseded is no event — it would close
// the gap its successor's acts go on answering — and the regrade of the successor is the first gap's. A
// successor's token beside the first gap's is one token; another gap's repeated token is left alone.
func TestAChainsSuccessorIsItsFirstGapFromItsMintOn(t *testing.T) {
	const other = "G-000000d4"
	tok := anchor.Token
	o := linkStream()
	o.add(linkLens, "mint", linkLens+":mint:1", linkMint(linkFirst, "", nil))
	o.add(linkLens, "mint", linkLens+":mint:9", linkMint(other, "", map[string]any{"class": "unsourced_claim"}))
	o.add(linkLens, "mint", linkLens+":mint:2", linkMint(linkNext, linkFirst, nil))
	o.add(linkLens, "register", linkLens+":register:#2", map[string]any{"agent_id": "e2"})
	o.add(linkLens, "mint", linkLens+":mint:3", linkMint(linkLast, linkNext, nil))
	o.add(linkLens, "close", linkLens+":close:1", map[string]any{"gap_id": linkFirst, "closure_class": "not_a_defect", "carried_from": linkFirst, "prose": "the successor carries it"})
	o.add(linkLens, "log", linkLens+":log:#1", oldLog("one"+tok(linkFirst)+tok(linkLast)+" apart"+tok(linkNext)+" other"+tok(other)+tok(other)))
	o.add(linkLens, "regrade", linkLens+":regrade:1", map[string]any{"gap_id": linkLast, "severity": "high", "basis": "heavier"})
	res, dst := replaySlice(t, o.evs, migrate.Options{})
	if len(res.Refusals) != 0 {
		t.Fatalf("refusals: %+v", res.Refusals)
	}
	if got := mintedIn(t, dst); !slices.Equal(got, []string{linkFirst, other}) {
		t.Errorf("the migrated mints are %v, want the first gap and the other", got)
	}
	if ls := res.SupersedeLinks; len(ls) != 2 || ls[1].Outcome != "amended" || ls[1].Ancestor != linkFirst {
		t.Errorf("the links are %+v, want the chain's later link an amend of the first gap", ls)
	}
	if !slices.Equal(res.AmendedAncestorActs, []int64{8}) {
		t.Errorf("the acts on the amended ancestor are %v, want its close alone", res.AmendedAncestorActs)
	}
	m, err := record.MergedEvents(dst)
	if err != nil {
		t.Fatal(err)
	}
	var acts []string
	for _, e := range m.Events {
		switch b := func() any { x, _ := recordpb.Body(e); return x }().(type) {
		case *recordpb.Regrade:
			acts = append(acts, "regrade "+b.GetGapId())
		case *recordpb.Close:
			acts = append(acts, "close "+b.GetGapId())
		case *recordpb.Log:
			if want := "one" + tok(linkFirst) + " apart" + tok(linkFirst) + " other" + tok(other) + tok(other); b.GetText() != want {
				t.Errorf("the seat's words read %q, want %q", b.GetText(), want)
			}
		}
	}
	if !slices.Equal(acts, []string{"regrade " + linkFirst}) {
		t.Errorf("the acts are %v, want the successor's regrade alone, on the first gap", acts)
	}
}
