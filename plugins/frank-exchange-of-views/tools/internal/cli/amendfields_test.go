package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B53: AN AMEND STATES WORDING AND NOTHING ELSE. The gap's class, subject, location and check kind
// are fixed at its mint: `amend` takes no flag for one, whatever wording it states beside it, and
// `mint` takes no `--supersedes`, so no mint replaces a gap. Each is refused as an unknown flag and
// records nothing.
func TestAnAmendStatesNoFixedFieldAndNoMintSupersedes(t *testing.T) {
	runDir := acceptRun(t)
	gap, err := mintQuote(t, runDir, "G", acceptS)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range [][2]string{{"--class", "unsourced_claim"}, {"--about-kind", "section"}, {"--about", "Findings"},
		{"--quote", "Volume recovered later"}, {"--check-kind", "source"}, {"--supersedes", gap}} {
		amends := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND)
		out, err := amendGap(t, runDir, lensSeat, gap, f[0], f[1], "--problem", "restated", "--reason", "r")
		heldRefusal(t, "amend "+f[0], out, err, "unknown flag: "+f[0])
		if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND); got != amends {
			t.Errorf("amend %s: amends on the record %d, want %d", f[0], got, amends)
		}
	}
	mints := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MINT)
	_, err = mintQuote(t, runDir, "S", "Volume recovered later", "--supersedes", gap)
	heldRefusal(t, "mint --supersedes", "", err, "unknown flag: --supersedes")
	if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MINT); got != mints {
		t.Errorf("mint --supersedes: mints on the record %d, want %d", got, mints)
	}
}

// T-B53: A KEYED RETRY OF A MINT IS COMPARED WITH THE MINT, not with the gap's current version: once
// the gap is amended, the mint restated word for word under its key returns its gap, and the mint
// restated in the amend's words is refused as another act under that key. Neither mints.
func TestAKeyedRetryOfAnAmendedGapsMintRestatesTheMint(t *testing.T) {
	runDir := acceptRun(t)
	gap, err := mintQuote(t, runDir, "G", acceptS)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := amendGap(t, runDir, lensSeat, gap, "--problem", "restated", "--required-fix", "the fix restated",
		"--acceptance-check", "the check restated", "--reason", "narrower"); err != nil {
		t.Fatalf("the amend: %v\n%s", err, out)
	}
	if again, err := mintQuote(t, runDir, "G", acceptS); err != nil || again != gap {
		t.Errorf("the mint's own retry under its key = %q %v, want %s", again, err, gap)
	}
	for _, c := range [][2]string{{"--problem", "restated"}, {"--fix", "the fix restated"}, {"--check", "the check restated"}} {
		_, err := mintQuote(t, runDir, "G", acceptS, c[0], c[1])
		if err == nil || !strings.Contains(err.Error(), c[0]) {
			t.Errorf("a retry under the key stating the amend's %s = %v, want refused naming it", c[0], err)
		}
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MINT); n != 1 {
		t.Errorf("mints on the record %d, want 1", n)
	}
}

// T-B53: THE VERB'S AMEND OF A DOCKETED GAP IS REFUSED naming its docketing, and with nothing recorded;
// the author's --accept of a gap about it is the one amend that lands there
// (TestTheAuthorTakesTheStatementOnAGapAboutItsGap).
func TestAnAmendOfADocketedGapIsRefusedByTheVerb(t *testing.T) {
	runDir := acceptRun(t)
	gap, err := mintQuote(t, runDir, "G", acceptS)
	if err != nil {
		t.Fatal(err)
	}
	d := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	asSeat(t, runDir, lensSeat, "register")
	out, err := amendGap(t, runDir, lensSeat, gap, "--problem", "restated", "--reason", "narrower")
	heldRefusal(t, "an amend of a docketed gap", out, err, d, "is docketed", "Nothing was recorded")
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND); n != 0 {
		t.Errorf("amends on the record %d, want none", n)
	}
}

// T-B53: EVERY SURFACE A SEAT READS A GAP'S WORDING ON PRINTS ITS CURRENT VERSION, and none the mint's:
// the lens's work list, the gap page, the board page and the debate, and the one-gap refusal's account
// of the gap held.
func TestEverySurfacePrintsTheAmendedWording(t *testing.T) {
	runDir := acceptRun(t)
	const problem, fix, check = "the minted problem words", "the minted fix words", "the minted check words"
	gap, err := mintQuote(t, runDir, "G", acceptS, "--problem", problem, "--fix", fix, "--check", check)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := amendGap(t, runDir, lensSeat, gap, "--problem", "the amended problem words", "--required-fix", "the amended fix words",
		"--acceptance-check", "the amended check words", "--reason", "narrower"); err != nil {
		t.Fatalf("the amend: %v\n%s", err, out)
	}
	asSeat(t, runDir, otherLens, "register")
	_, refusal := runMint(t, "--run", runDir, "--seat-id", otherLens, "--key", "dup", "--quote", acceptS, "--class", "spec_underspecification",
		"--problem", "p", "--fix", "f", "--check-kind", "document", "--check", "c", "--severity", "medium", "--likelihood", "medium",
		"--impact", "medium", "--complexity", "low")
	if refusal == nil {
		t.Fatal("a second gap of the class on the sentence landed")
	}
	surfaces := map[string]string{"the one-gap refusal": refusal.Error()}
	for name, args := range map[string][]string{
		"show work":    {"show", "work", "--run", runDir, "--seat-id", lensSeat, "--json"},
		"show board":   {"show", "board", "--run", runDir, "--seat-id", lensSeat},
		"show changes": {"show", "changes", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--json"},
	} {
		out, err := runAt(t, args...)
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		surfaces[name] = out
	}
	for name, s := range surfaces {
		if !strings.Contains(s, "the amended problem words") {
			t.Errorf("%s does not print the gap's current problem:\n%.1500s", name, s)
		}
		for _, old := range []string{problem, fix, check} {
			if strings.Contains(s, old) {
				t.Errorf("%s prints the mint's %q", name, old)
			}
		}
	}
}
