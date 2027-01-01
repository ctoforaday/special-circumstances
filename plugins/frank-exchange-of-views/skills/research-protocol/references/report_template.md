# The report set

What a run hands over is a SET of documents, assembled from the record by the bench's assemble act.
Nothing is authored at assembly. The map of the set — each document, its sections in shipping order,
who composes each, from what, and how content reaches it — is written from the table assembly ships
by, and it stands in the definitions of the two seats that act on it: blue-synthesizer's and
lead-judge's. This file says why the set is shaped as it is.

**Two ownership classes.**

- **blue's** — authored by blue INSIDE the report (the lanes' parts, then the synthesizer's and
  blue's acts), audited by red every sitting (a lens is delivered the whole report at its first
  sitting and its full re-read at its next, and every edit since its pin after that), and SHIPPED AS
  WRITTEN, in the order written. A synthesis surface authored at assembly would be authored after
  red's last audit, so it lives in the audited document instead. A missing one is never filled: it
  ships nothing.
- **the tool's** — composed from the record. The source of truth is the record,
  `records/record.db`; the views are rendered from it on read, never materialized.

**One order.** The report's text ships in the order its author writes it: the title, TL;DR, The
Catechism, the report's own sections, Open questions. Every edit refuses a text that holds one of
those out of its place, a lane's part holds none of the rest but the report's own sections, and the
refusal names the section and where it belongs. The tool's sections of report.md stand between the
report's own sections and Open questions; assembly moves no line of the text.

**The report's structure is its author's.** The title, TL;DR, Catechism and Open questions are the
surfaces the report is asked to carry, with the body between them; no other heading is required of
it, and none is audited for being absent. What is audited is whether the structure carries the
argument.

**What blue's surfaces hold.**

- The TL;DR is 3–6 sentences: the answer, the confidence, the sharpest caveat.
- The Catechism is the agreed answers and the case against at full strength (`catechism_template.md`).
- Open questions are what the answers raise and nobody took up. A question the research took up is
  never listed there alone: it is an inquiry on the record, deferred or abandoned where nothing
  answered it.

**What the tool's inquiry sections mean.** Research areas is what was answered: the inquiries confirmed
or refuted. Future research directions is what the question still needs: those deferred or abandoned,
and any a run that ended without a PASS left unfinished. Alternatives considered is what was declined:
what the question does not need, or another inquiry asks. A future research direction is a proposal a
human selects, never an automatic seed of another run.

**Why a set.** Measured on the archived runs, 70–76% of a single report.md was about the run, not
the subject — the transcript, the board in full, an operator log LARGER THAN THE ENTIRE RESEARCH
ARGUMENT — and the research the run was commissioned for was a quarter of the file. Six audiences
were unioned into one artifact, so none could be addressed, revised or linked without the other
five. NOTHING IS DROPPED BY THE SPLIT: every section still ships, in exactly one document, and the
union is the directory. Empty documents are not written at all.

Each document opens with the run's title, a link bar over the set, and a rule. report.html renders
the same set with real tabs and cross-document identity links.
