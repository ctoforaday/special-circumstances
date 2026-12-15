package fuzz

import "testing"

// A GAP IS IN THE DRIVE'S MODEL WITH ITS MINTER FROM THE MINT THE RECORD ADMITTED (mintAdmitted): a
// sibling lens's arm reads the model between the mint and whatever the mint site notes after it, and
// minterOf answers the first lens for a gap the model holds no minter of. The mint here passes
// execCall and no mint site notes it.
func TestAnAdmittedMintIsInTheModelWithItsMinter(t *testing.T) {
	const lens = "red-lens-logic"
	if fuzzLensSeats[0] == lens {
		t.Fatalf("the first lens is %s, the fixture's minter: minterOf answers it for an unknown gap", lens)
	}
	r := stagedRunner(t)
	if err := r.stagePart(lanePartText("blue-lane-1")); err != nil {
		t.Fatal(err)
	}
	r.sit("lens", lens)
	out := r.mustExec(t, "--json", "mint", "--seat-id", lens, "--quote", "A § fuzz sentence to anchor findings.",
		"--class", "false_universal", "--check-kind", "document", "--check", "acc", "--problem", "fuzz problem",
		"--fix", dirIgnore, "--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason")
	if got := r.minterOf(gapIDOf(out)); got != lens {
		t.Errorf("the model holds %q the minter of the admitted mint, want %s: %s", got, lens, firstLine(out))
	}
}
