package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/sittingwrite"
)

// EVERY SEAT'S `question` VIEW HOLDS THE QUESTION WHOLE, in both its forms, above the parts and where the
// run has none. A delivery too long to hold it names this view, so the text it left out has to be here,
// in every role's.
func TestTheQuestionViewHoldsTheQuestionWholeInBothForms(t *testing.T) {
	runDir := newRun(t)
	question := strings.Repeat("Is it so, `whole` & \"as typed\" — § ", 400) + "\n\nand to its last word?"
	if len(question) <= sittingwrite.DeliveryBudget {
		t.Fatal("the question fits one delivery, so this test says nothing of one that does not")
	}
	storeQuestion(t, runDir, question)
	for name, files := range map[string]int{"corpus": 25, "notes.md": 0} {
		path := filepath.Join(runDir, record.InputsDir, name)
		if files == 0 {
			if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for i := range files {
			f := filepath.Join(path, string(rune('a'+i)))
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for i := range 25 {
		if err := os.WriteFile(filepath.Join(runDir, record.InputsDir, "z"+string(rune('a'+i))), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, seat := range []string{"frontier", "blue-lane-1", "blue-synthesize", "blue-respond", "red-lens-logic", "red-chair", "judge"} {
		bare, err := run(t, "show", "--run", runDir, "--seat-id", seat, "question")
		if err != nil {
			t.Fatalf("%s has no question view: %v", seat, err)
		}
		at, files, parts := strings.Index(bare, question), strings.Index(bare, "\n- corpus/ (25 files)\n- notes.md\n- za\n"), strings.Index(bare, "split into no question part")
		if at < 0 || files < at || parts < files || !strings.Contains(bare, "\n- zy\n") {
			t.Errorf("%s: the page does not print the question whole, then every staged file, then the parts (%d, %d, %d)", seat, at, files, parts)
		}
		out, err := run(t, "show", "--run", runDir, "--seat-id", seat, "question", "--json")
		if err != nil {
			t.Fatal(err)
		}
		var got record.QuestionJSON
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatal(err)
		}
		if got.Question != question || got.QuestionUnreadable != "" || len(got.StagedFiles) != 27 || got.Parts == nil {
			t.Errorf("%s: --json holds %d characters of the question, unreadable %q, %d staged files, parts %v", seat, len(got.Question), got.QuestionUnreadable, len(got.StagedFiles), got.Parts)
		}
	}
	// A SELECTION NARROWS THE LISTS AND NEVER THE QUESTION.
	out, err := run(t, "show", "--run", runDir, "--seat-id", "judge", "question", "--match", "corpus")
	if err != nil {
		t.Fatal(err)
	}
	var got record.QuestionJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Question != question || len(got.StagedFiles) != 1 {
		t.Errorf("a selection does not keep the question and the one file it names (%v): %d files", err, len(got.StagedFiles))
	}
}

// A QUESTION THAT CANNOT BE READ IS ITS REASON in both forms, never a blank, and the parts still print.
func TestTheQuestionViewSaysWhyItHoldsNoQuestion(t *testing.T) {
	runDir := actFixture(t)
	part := splitPart(t, runDir)
	_ = os.Remove(filepath.Join(runDir, record.InputsDir, record.RunConfigName))
	const why = "inputs/run-config.json is not there"
	bare, err := run(t, "show", "--run", runDir, "--seat-id", "judge", "question")
	if err != nil || !strings.Contains(bare, "It could not be read: "+why) || !strings.Contains(bare, part) {
		t.Errorf("the page does not say why it holds no question above its parts (%v):\n%s", err, bare)
	}
	out, err := run(t, "show", "--run", runDir, "--seat-id", "judge", "question", "--json")
	var got record.QuestionJSON
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.QuestionUnreadable != why || got.Question != "" || len(got.Parts) == 0 {
		t.Errorf("--json does not say why it holds no question (%v):\n%s", err, out)
	}
}
