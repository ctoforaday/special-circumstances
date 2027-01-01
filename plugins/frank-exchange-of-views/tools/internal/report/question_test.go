package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/yuin/goldmark/ast"
	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// markedUpQuestion is a question that would be a heading, a list, code, a table, a link, a note, a tag
// and more, were any of it read as markup.
const markedUpQuestion = "Is `rm -rf $HOME` *ever* safe & sound?\n\n## Not a heading\n- not an item\n+ nor this\n1. nor a number\n2) nor that\n" +
	"***\n===\n---\n\n    indented words\n\tand a tab\n| a | b |\n|---|---|\n> quoted\n```\nfenced\n```\n~~~\n~~struck~~ _under_ __strong__\n" +
	"<b>bold</b> <!--cite:C-00000001--> &amp; &#65; [a](https://x.invalid/a_b) https://x.invalid/a_b*c www.x.invalid/~d WWW.x.invalid ![i](j) [^1]\n[^1]: a note\n[r]: https://x.invalid\n" +
	`a \* backslash, and one last \`

// setQuestion stores question as the one the run was asked, where setup stores it.
func setQuestion(t *testing.T, runDir, question string) {
	t.Helper()
	b, err := json.Marshal(record.RunConfig{Topic: question})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(runDir, record.InputsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, record.RunConfigName), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// inked is s without its whitespace, a quote's breaks and kept indents among it.
func inked(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// RUN.MD PRINTS THE QUESTION WHOLE, AS TEXT, ABOVE THE PARTS IT WAS SPLIT INTO, and report.md prints
// none of it. The quote holds paragraphs of text and nothing else on either reading, and what a reader
// sees is every character the operator typed, in the .md and on report.html.
func TestTheRunDocumentPrintsTheQuestionWholeAsText(t *testing.T) {
	dir, run := seededRun(t,
		recordtest.Event(t, "blue-synthesize", &recordpb.ReportPart{Text: proto.String("# On deletion\n\n## TL;DR\n\nIt is not.\n")}),
		recordtest.Event(t, "frontier", &recordpb.QuestionPart{PartId: proto.String("S-0000000a"), Text: proto.String("whether deletion is safe")}))
	setQuestion(t, dir, markedUpQuestion)
	set, err := AssembleShipped(run)
	if err != nil {
		t.Fatal(err)
	}
	md, ok := set.textOf(FileRun)
	if !ok {
		t.Fatal("no run.md")
	}
	at, table := strings.Index(md, "The question this run was asked:"), strings.Index(md, "| S-0000000a |")
	if at < 0 || table < at {
		t.Fatalf("run.md does not print the question above its parts:\n%s", md)
	}
	quotes := 0
	for name, root := range map[string]ast.Node{"report.html's": parsePage([]byte(md)), "the .md's": parseCode([]byte(md))} {
		for n := root.FirstChild(); n != nil; n = n.NextSibling() {
			if n.Kind() != ast.KindBlockquote {
				continue
			}
			quotes++
			_ = ast.Walk(n, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
				switch n.Kind() {
				case ast.KindBlockquote, ast.KindParagraph, ast.KindText:
				default:
					if entering {
						t.Errorf("on %s reading the question holds a %s", name, n.Kind())
					}
				}
				return ast.WalkContinue, nil
			})
		}
	}
	if quotes != 2 {
		t.Errorf("run.md holds %d block quotes over its two readings, want the question alone on each", quotes)
	}
	if got := pageText(md); !strings.Contains(inked(got), inked(markedUpQuestion)) {
		t.Errorf("run.md does not read as the question typed:\n%s", got)
	}
	fam, err := record.FamilyOf(run)
	if err != nil {
		t.Fatal(err)
	}
	if got := textOf(RenderSite(set, fam)); !strings.Contains(inked(got), inked(markedUpQuestion)) {
		t.Errorf("report.html does not read as the question typed:\n%s", quoted(markedUpQuestion))
	}
	if report, _ := set.textOf(FileReport); strings.Contains(report, "Not a heading") || strings.Contains(report, "question this run was asked") {
		t.Errorf("report.md prints the operator's question:\n%s", report)
	}
}

// A RECORD WITH NO QUESTION PART STILL PRINTS THE QUESTION, AND ONE WHOSE QUESTION CANNOT BE READ — its
// settings missing, malformed or blank — SAYS WHY IN ITS PLACE, and assembles either way.
func TestTheQuestionPrintsWithNoPartsAndItsAbsenceIsSaid(t *testing.T) {
	section := func(t *testing.T, run record.Run) string {
		t.Helper()
		set, err := AssembleShipped(run)
		if err != nil {
			t.Fatal(err)
		}
		md, _ := set.textOf(FileRun)
		_, after, ok := strings.Cut(md, "## The question's coverage\n\n")
		if !ok {
			t.Fatalf("run.md has no section on the question:\n%s", md)
		}
		out, _, _ := strings.Cut(after, "\n## ")
		return strings.TrimSpace(out)
	}
	part := func(t *testing.T) *record.Event {
		return recordtest.Event(t, "blue-synthesize", &recordpb.ReportPart{Text: proto.String("# On 91\n\n## TL;DR\n\nIt is not.\n")})
	}
	dir, run := seededRun(t, part(t))
	if got, want := section(t, run), "The question this run was asked could not be read: inputs/run-config.json is not there"; got != want {
		t.Errorf("a run with no settings prints\n%s\nwant\n%s", got, want)
	}
	setQuestion(t, dir, " \n")
	if got, want := section(t, run), "The question this run was asked could not be read: inputs/run-config.json holds no question"; got != want {
		t.Errorf("a run with a blank question prints\n%s\nwant\n%s", got, want)
	}
	if err := os.WriteFile(filepath.Join(dir, record.InputsDir, record.RunConfigName), []byte(`{"topic": `), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := section(t, run); !strings.HasPrefix(got, "The question this run was asked could not be read: ") || !strings.Contains(got, "run-config.json") {
		t.Errorf("a run with malformed settings prints\n%s", got)
	}
	setQuestion(t, dir, "Is 91 prime?")
	if got, want := section(t, run), "The question this run was asked:\n\n> Is 91 prime?"; got != want {
		t.Errorf("a record with no part prints\n%s\nwant\n%s", got, want)
	}
}
