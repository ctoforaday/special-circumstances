---
name: research-protocol
description: Use when performing or auditing deep research — the tool-mediated exchange, the bibliography, how the report is read, and the report set's structure.
disable-slash-command: true
user-invocable: false
---

# research-protocol

Research that survives an adversary.

## The bibliography

- **The bibliography is blue's citations.** A source red goes and finds for a claim blue made is
  read against that sentence and places no anchor, footnote or Bibliography entry: where it backs
  a sentence the report cites nothing for, the lens mints a gap asking blue to cite a source, and
  where it refutes the sentence, a gap quoting the sentence that the source states otherwise. Blue
  answers with a citation, and a lens reads blue's citation. A `refutes` or `absent` reading of a
  citation is not a reference backing the sentence and is never spliced: it is red finding the text
  unsupported, which is a defect, and the lens mints the gap about the citation on that reading —
  until it does, the reading is the lens's debt and holds the PASS; from the mint on, the gap does.

## The exchange is TOOL-MEDIATED

Everything the two sides exchange — gaps, closures, citations, computations, edits,
inquiries, disputes, log entries, opinions — is an **event on the record**, written through a
verb that can refuse it, and read back through a projection. This is the governing clause
of the protocol, not a storage preference: a hand-written file is an exchange nothing
validated, and a fact recovered from a filename or a prose substring is one only pretending
to be mediated. Both fail the same way — **by returning a plausible zero**, which reads
exactly like a clean board. See [[facts-are-fields]].

The report set is the instructive non-exception: prose, because its audience is human. But
every point of *argument* in it carries a tool-placed anchor — `cite:` where a source backs
a claim, `computation:` where a program blue ran settles it, `gap:` where red
holds a gap open — and a rewrite that drops one is refused: an anchor leaves only by a retire naming
it, or with its sentence in a cut. Write for the reader; put what the machinery depends on in a field.

## Reading the report

There is no search index.

**The report arrives on the work list** — every seat's work arrives one item at a time, and
report text only after a tool call, never at dispatch. A lens is delivered blue's report
whole, in context, at its first sitting and once more at its next — its full re-read — and at
every other sitting each edit since its pin as the whole paragraphs it touched, before and after,
with the passages of its own gaps; the chair is delivered each stale area's changes it has not
borne. A snippet NEVER substitutes:
a decontextualized quote is how audits go blind, which is why a change arrives as whole
paragraphs. The tool records what it delivered when a delivery's last item reaches the seat, and
the envelope waits until it has; a delivery that cannot advance ends the seat's turn at once; a
close and a spot-check stand only on delivered text; the bench rules on the parties' statements on the record, and no ruling stands on delivered text. Where the
report stands at a lens's pin and its full re-read is behind it, the read it is owed is the one
already performed, and performing it again returns the same bytes to the same reader. Reading the report yourself is context: it
records nothing and moves no pin. Under a harness whose hooks cannot yet deliver report text into
a seat's context — Antigravity today — no delivery is recorded and the run cannot PASS.

To find text inside the run's own artifacts, search for it lexically — with the search tool the
session offers, or the shell's `grep` where it offers none: the terms you want are the terms you
already have, and a lexical match over a known file beats a ranked guess over a corpus. A search's
count mode — the search tool's or `grep -c` — counts LINES, not occurrences (anchor patterns when counting).
A cached source is the exception: search it with the run's source search, which reads it as a citation is
located in it and says, at each hit, whether its sentence can be quoted as printed. An exhaustive search, by
literal text or by regular expression, returns every hit, so it alone proves that ITS TERMS are absent; ranked
hybrid retrieval helps when you do not know the wording, but its results are cut and prove nothing absent. A
claim that a THING is absent — no earlier decision, no such file, nothing kept — needs the other names the
thing goes by: search again in words the first search did not use, and word the sentence to what was searched
and where. Where blue records such a search as a computation, it places it on the sentence that states the
absence, so the lens that judges the computation judges that sentence.

## Report structure

What a run hands over is a SET, not a file (see `references/report_template.md`), and every document
in it opens with a link bar to the others.

`report.md` is the research: verdict stamp (the word alone — its argument opens *Read this
first*) → **the TL;DR** (the answer, the confidence, the sharpest caveat) → **the Catechism**
(`references/catechism_template.md` — the worth-our-time decision,
adapted from Heilmeier) → **the report's own sections** (the argument, in the order and under the
headings its author chose — each names the reader's question it answers; no heading is required,
and red audits whether the structure carries the argument, never whether a section of a given name
exists) → risk matrix (graded likelihood × impact × complexity, including risk-accepted items
with rationale) → **the three
inquiry sections, Research areas, Future research directions and Alternatives considered** (composed by the tool from the inquiries on the record, one row per inquiry under the heading its fate names; blue records each inquiry and what became of it, and writes none of the three into the report) → **open questions, left open by this run** (authored by blue into the report's `## Open questions`, audited by red every sitting it has moved) →
footnotes (with access dates).

**The report's text ships in the order it is written.** Blue writes the TL;DR first, the Catechism
second, its own sections in the order it chooses and the open questions last; freezing the report
and every edit refuse a text that holds one of those out of its place, so the order red audits is
the order a reader gets. The tool's sections stand between blue's last section of its own and the
open questions, and move no line of blue's text.

The debate's own documents are beside it, one per audience: `docket.md` (the board in
full), `debate.md` (the transcript), `judgments.md` (motions and rulings), `inquiries.md`
(the inquiries and the path each took), `evidence.md` (the computations, and each citation with every reading of it), `run.md` (the log, record verification, cost), `CHANGELOG.md` (the asks a later
certification superseded, and every edit with blue's reason). Nothing is summarized away by the split — the union is the
directory, indexed by `README.md`.

THE CITATION AND COMPUTATION LAYERS ARE WOVEN PER DOCUMENT. A footnote definition cannot cross a file
boundary, so each document numbers the references it carries, citations and computations alike, in
order of first appearance, so one computation can carry a different number in another document. Name a
computation by its id (`K-…`) and a citation by its id (`C-…`), never by a footnote number.
