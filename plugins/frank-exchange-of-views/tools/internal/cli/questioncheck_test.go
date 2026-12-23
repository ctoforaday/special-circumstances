package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE LOGIC LENS JUDGES A PART'S COVERAGE WITH ITS REASON. Driven through the command line, end to
// end: a check with no reason, or an empty one, is refused as a missing field and records nothing;
// the check with its reason is recorded once however often the same check is sent; a second
// judgement while it stands is refused; and the standing check prints, with its seat and its reason,
// in the question projection and on its wire form — and leaves both once blue records coverage again.
func TestTheLogicLensChecksAQuestionPartWithItsReason(t *testing.T) {
	runDir := actFixture(t)
	logic := record.QuestionPartOwner()
	part := splitPart(t, runDir)
	must(t, runDir, "question", "cover", "--seat-id", "blue-respond", "--id", part, "--as", "covered", "--reason", "the report answers it")
	castTheLogicLens(t, runDir)

	check := func(extra ...string) (string, error) {
		t.Helper()
		return runAt(t, append([]string{"question", "check", "--run", runDir, "--seat-id", logic, "--id", part}, extra...)...)
	}
	// checks is the checks of this part on the record; the fixture's settled part holds its own.
	checks := func() int {
		t.Helper()
		n := 0
		for _, e := range eventsOfWord(t, runDir, "question_part_check") {
			if b, ok := recordpb.BodyAs[*recordpb.QuestionPartCheck](e); ok && b.GetPartId() == part {
				n++
			}
		}
		return n
	}
	row := func() record.QuestionPartRow {
		t.Helper()
		out, err := run(t, "show", "--run", runDir, "--seat-id", logic, "question", "--json")
		if err != nil {
			t.Fatal(err)
		}
		var got record.QuestionJSON
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("show question --json: %v\n%s", err, out)
		}
		for _, p := range got.Parts {
			if p.ID == part {
				return p
			}
		}
		t.Fatalf("show question --json lists no part %s:\n%s", part, out)
		return record.QuestionPartRow{}
	}

	// NO REASON, AND AN EMPTY ONE: the schema's refusal, in its words for what the reason is.
	for what, args := range map[string][]string{
		"a check with no --reason":     {"--json"},
		"a check with an empty reason": {"--reason", "", "--json"},
		"a check with a blank reason":  {"--reason", " \n", "--json"},
	} {
		out, err := check(args...)
		if err == nil {
			t.Fatalf("%s was recorded:\n%s", what, out)
		}
		if !strings.Contains(out+err.Error(), string(feov.MissingField)) || !strings.Contains(out+err.Error(), "which text of the report answers the part") {
			t.Errorf("%s was refused, but not as a missing field naming what the reason is:\n%s\n%v", what, out, err)
		}
	}
	if n := checks(); n != 0 {
		t.Fatalf("the record holds %d check(s) after three refused ones, want none", n)
	}
	if got := row(); got.State != record.PartUnchecked || got.Check != "" || got.CheckedBy != "" {
		t.Errorf("after the refused checks the part reads state %q, check %q by %q; want %q and no check", got.State, got.Check, got.CheckedBy, record.PartUnchecked)
	}

	const reason = "§2 states the parser accepts an empty body and cites its test, which is the part's own test"
	out, err := check("--reason", reason)
	if err != nil {
		t.Fatalf("the logic lens's check, with its reason, was refused: %v", err)
	}
	if !strings.Contains(out, part+" checked") {
		t.Errorf("the check's reply does not name the part it judged:\n%s", out)
	}

	// THE SAME CHECK AGAIN records nothing and says so.
	out, err = check("--reason", reason, "--json")
	if err != nil {
		t.Fatalf("the same check again was refused; it records nothing and says so: %v", err)
	}
	var env struct {
		Result struct {
			Repeated bool `json:"repeated"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil || !env.Result.Repeated {
		t.Errorf("the same check again does not say it repeated one already on the record (%v):\n%s", err, out)
	}
	if n := checks(); n != 1 {
		t.Errorf("the record holds %d checks after the same check twice, want 1", n)
	}

	// A SECOND JUDGEMENT WHILE ONE STANDS is refused.
	if _, err = check("--reason", "a different account of the same coverage"); err == nil || !strings.Contains(err.Error(), "a check of question part "+part+" stands") {
		t.Errorf("a second check while one stands = %v, want the refusal naming the check that stands", err)
	}
	if n := checks(); n != 1 {
		t.Errorf("the record holds %d checks after a refused second one, want 1", n)
	}

	if got := row(); got.State != record.PartSound || got.CheckedBy != logic || got.Check != reason {
		t.Errorf("show question --json reads state %q, check %q by %q; want %q, %q by %q", got.State, got.Check, got.CheckedBy, record.PartSound, reason, logic)
	}
	bare, err := run(t, "show", "--run", runDir, "--seat-id", logic, "question")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bare, "checked by "+logic+": "+reason) {
		t.Errorf("show question does not print the check that stands, with its seat and its reason:\n%s", bare)
	}

	// COVERAGE RECORDED AGAIN — the same coverage included — leaves the check stale, and its reason
	// leaves the projection with it.
	must(t, runDir, "question", "cover", "--seat-id", "blue-respond", "--id", part, "--as", "covered", "--reason", "the report answers it, in §2")
	if got := row(); got.State != record.PartUnchecked || got.Check != "" || got.CheckedBy != "" {
		t.Errorf("after a new coverage the part reads state %q, check %q by %q; want %q and no check", got.State, got.Check, got.CheckedBy, record.PartUnchecked)
	}
}
