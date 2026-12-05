package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// THE CHANGE VIEW LISTS A FATE OR A PART THAT NAMES A GAP (#1695 §III.B1, item 5): a gap about an
// inquiry is answered by the fate blue records naming it, which changes no report text; `show changes
// --id` lists it beside the edits, in JSON and markdown, and an unscoped view lists none.
func TestTheChangeViewListsAFateNamingTheGap(t *testing.T) {
	runDir := seatRun(t)
	if _, err := run(t, "inquiry", "propose", "--run", runDir, "--seat-id", "blue-respond", "--question", "test primality by trial division"); err != nil {
		t.Fatal(err)
	}
	inquiry := ""
	for _, e := range events(t, runDir) {
		if a := e.GetInquiry(); a != nil {
			inquiry = a.GetInquiryId()
		}
	}
	const lens = "red-lens-logic"
	registerSeatOnce(t, runDir, lens)
	if _, err := runAt(t, "inquiry", "record", "--run", runDir, "--seat-id", "blue-respond", "--id", inquiry, "--as", "confirmed", "--reason", "trial division found 7"); err != nil {
		t.Fatal(err)
	}
	out, err := runMint(t, "--run", runDir, "--seat-id", lens, "--key", "G1", "--class", "spec_underspecification", "--about-kind", "inquiry", "--about", inquiry,
		"--problem", "The trial-division approach states no bound.", "--check-kind", "document", "--check", "the bound is stated",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
	if err != nil {
		t.Fatalf("the gap about the inquiry: %v\n%s", err, out)
	}
	g := gapID(out)
	if out, err := runAt(t, "inquiry", "record", "--run", runDir, "--seat-id", "blue-respond", "--id", inquiry, "--as", "confirmed",
		"--reason", "trial division to the square root found 7", "--answers", g); err != nil {
		t.Fatalf("blue's fate naming the gap: %v\n%s", err, out)
	}
	js, err := run(t, "show", "--run", runDir, "--seat-id", "blue-respond", "--json", "changes", "--id", g)
	if err != nil {
		t.Fatalf("show changes --id: %v\n%s", err, js)
	}
	var v struct {
		FatesAndParts []struct {
			Kind, ID, Word string
		} `json:"fates_and_parts"`
	}
	if err := json.Unmarshal([]byte(js), &v); err != nil {
		t.Fatalf("the view is not JSON: %v\n%s", err, js)
	}
	if len(v.FatesAndParts) != 1 || v.FatesAndParts[0].Kind != "fate" || v.FatesAndParts[0].ID != inquiry || v.FatesAndParts[0].Word != "confirmed" {
		t.Errorf("show changes --id %s lists %+v, want the one fate of %s naming it", g, v.FatesAndParts, inquiry)
	}
	md, err := run(t, "show", "--run", runDir, "--seat-id", "blue-respond", "changes", "--id", g)
	if err != nil {
		t.Fatalf("show changes --id (markdown): %v\n%s", err, md)
	}
	if !strings.Contains(md, "inquiry "+inquiry+" recorded confirmed") {
		t.Errorf("the markdown view does not list the fate naming %s:\n%s", g, md)
	}
	all, err := run(t, "show", "--run", runDir, "--seat-id", "blue-respond", "--json", "changes")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(all, `"fates_and_parts": []`) {
		t.Errorf("the unscoped view lists fates or parts:\n%s", all)
	}
}
