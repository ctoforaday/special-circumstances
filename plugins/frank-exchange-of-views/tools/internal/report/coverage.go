package report

import (
	"fmt"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE REPORT STATES EACH PART OF ITS QUESTION IT DOES NOT ANSWER, AND THE TOOL COMPOSES THE SENTENCE
// (ruled by gblock 2026-11-11, J: a limitation's cause is a field on the coverage record, and the tool
// composes the sentence). The cause is the part's coverage — its sources not obtained, or the part
// excluded from the report's answer — and the sentence is in the subject's voice: it says what the
// report does not answer and why, never how the run went. The coverage's free reason is the logic
// lens's to judge and is printed in run.md's coverage table, never here.

// coverageSentence is report.md's sentence for a question part not covered, "" for a covered part or
// one with no coverage on the record.
func coverageSentence(p record.QuestionPartRow) string {
	text := strings.TrimRight(strings.TrimSpace(p.Text), ".?!")
	switch p.Coverage {
	case recordpb.Word(recordpb.PartCoverage_PART_COVERAGE_NOT_OBTAINED):
		return "*" + text + "* is not answered here: its sources could not be obtained."
	case recordpb.Word(recordpb.PartCoverage_PART_COVERAGE_EXCLUDED):
		return "*" + text + "* is not answered here: it lies outside this report's answer."
	}
	return ""
}

// questionCoverage is run.md's section on the question: the question the run was asked, whole, above
// the parts it was split into, so a reader can put the two side by side. A record with no part still
// prints the question. A run whose settings hold none that can be read says so with the reason in its
// place, and assembles all the same.
func questionCoverage(run record.Run, parts []record.QuestionPartRow) string {
	question, err := record.AskedQuestion(run)
	above := "The question this run was asked:\n\n" + quoted(question)
	if err != nil {
		above = "The question this run was asked could not be read: " + literal(err.Error())
	}
	if table := coverageTable(parts); table != "" {
		return above + "\n\n" + table
	}
	return above
}

// quoted is s as a block quote that reads as s: each character is text (literal), each line keeps its
// indent and its end, and a blank line stays one.
func quoted(s string) string {
	lines := strings.Split(strings.TrimSpace(lineEnds.Replace(s)), "\n")
	for i, line := range lines {
		body := strings.TrimLeft(line, " \t")
		if strings.TrimSpace(body) == "" {
			lines[i] = ">"
			continue
		}
		indent := strings.ReplaceAll(line[:len(line)-len(body)], "\t", "    ")
		lines[i] = "> " + strings.Repeat("&nbsp;", len(indent)) + literal(strings.TrimRight(body, " \t"))
		if i+1 < len(lines) && strings.TrimSpace(lines[i+1]) != "" {
			lines[i] += "\\"
		}
	}
	return strings.Join(lines, "\n")
}

// literal is one line of text as markdown that reads as it was typed: every character that could open
// markup, and a URL's start, which a reader links by itself and reads no escape inside, is escaped.
func literal(line string) string {
	var b strings.Builder
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case strings.IndexByte("\\`*_[]<>#~|!$", c) >= 0,
			c == ':' && strings.HasPrefix(line[i:], "://"),
			c == '.' && i >= 3 && strings.EqualFold(line[i-3:i], "www"),
			// A line's own opener: a list item's, a setext heading's underline or a thematic break's.
			i == 0 && (c == '-' || c == '+' || c == '='),
			(c == '.' || c == ')') && i > 0 && strings.Trim(line[:i], "0123456789") == "":
			b.WriteByte('\\')
		case c == '&':
			// A character reference, not a backslash: report.html resolves references after it takes the
			// escapes out (textValue), so `\&lt;` would print there as `<`.
			b.WriteString("&amp;")
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// coverageTable is the parts of the question, one row each: each question part with its coverage,
// the reason recorded for it and whether a check stands, with that check's seat and reason — "" where
// the record holds no part.
func coverageTable(parts []record.QuestionPartRow) string {
	if len(parts) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("| Part | Question part | Coverage | Reason | Checked |\n|---|---|---|---|---|\n")
	for _, p := range parts {
		cov, reason, checked := p.Coverage, p.Reason, "no"
		if cov == "" {
			cov = "none recorded"
		}
		if p.State == record.PartSound {
			checked = "yes (" + p.CheckedBy + "): " + cell(p.Check)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", p.ID, cell(p.Text), cov, cell(reason), checked)
	}
	return b.String()
}

// partsAt is the question parts by coverage at a point on the assembly's run.
func (a *assembly) partsAt(point int64) (record.PartCoverages, error) {
	return record.PartCoveragesAt(a.run, point)
}
