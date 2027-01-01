# OCR moves from Tesseract to a local model: Granite Docling V2 on LiteRT-LM

> STATUS: draft, 2027-01-01. Not audited. gblock ruled the direction and three forks (§I.4). Nothing is built.
> **Parts, in order:** 0 (observe, CI only, never merged), A (publish the model and its library once), B (a scan is
> read in the background; today's engine), C (the engine swap; Tesseract is deleted). Quality passes follow in a plan
> of their own (§I.6).
> **Base.** Censuses are against main at `8a6ac38e1`.
> **Measurements** marked *bench* are from the 250-page public benchmark and our 12 corpus pages, 2026-12-26/27:
> branches `bench/ocr-granite-public` and `bench/ocr-granite-docling`, runs 52024309765, 52033460428, 52033526841,
> 51899829294 and 51903781396. They ran on GitHub's 4-CPU Linux machines inside gVisor.
> **Open:** one question for gblock (§I.4, last paragraph).
> **It ends** `plans/native-helpers.md` Part 2's engine and every `plans/ocr-*.md` and `plans/local-ocr.md` design that
> tunes Tesseract. It uses the shared helper of `plans/feov-embed-persistent.md` and does not change its protocol.

## I. Summary & Goals

### 1. Objective

A PDF without a text layer is read by Granite Docling V2 500M, run by LiteRT-LM inside the `feov-ocr` helper, instead
of by Tesseract. `fetch` returns at once and the pages are read in the background. Tesseract, Leptonica, the English
language data and the Go code that rebuilds tables from word boxes are deleted.

### 2. The value case

Character error against IBM's reference, 250 public pages (*bench*):

| Pages | The file this plan ships | Tesseract today |
|---|---:|---:|
| Typed old scans | 25.0% (3.6% without the 7 pages its window cuts) | 12.3% |
| Tables | 4.8% | 11.4% |
| Several columns | 3.7% | 6.1% |
| Headers and footers | 4.1% | 10.9% |
| Tiny text | 9.2% | 3.0% |
| Handwriting | 41% | 101% |
| Everything without math | 11.8% | 15.3% |

- Tests passed: tables 82% against 8%; typed scans 66% against 44%. FEOV's table figure is low partly because it
  writes no table for 166 of 242 tests.
- Formulas come out as LaTeX, where Tesseract gives none.
- About 3,700 lines of table and layout reconstruction go, with the open defects that live in them (§III.C.8).

**What gets worse:**

- Time: 47 s a page (median) against 4.5 s.
- Memory: 5.0 GB at peak against about 200 MB a process. A machine without it reads no scans.
- A first download of about 1 GB.
- Tiny text: 9.2% error against 3.0%.
- A dense page can be cut off. The page says so.
- Pages scanned sideways are no longer turned, until the quality passes.
- Musl systems (Alpine) read no scans.
- It is wrong without a warning more often: of the pages with over 10% error, outside math and handwriting, 27 of 38
  carry no signal (Tesseract: 18 of 52, with 26 false alarms).

**The naive version** is to swap the engine and change nothing else. It fails on time: a 24-page scan, the one real
scan found in the runs this machine still holds (1 of 56 PDFs), takes about 19 minutes, and a seat's command is killed
at 10. That is why Part B exists.

### 3. Success criteria

1. On the 239 pages of the benchmark that the window does not cut, the shipped helper's character error is within 0.5
   points of the bench's reading of the same pages.
2. The 7 typed scans cut in the bench: at least 5 are read whole (§II.4).
3. `fetch` of a scan returns in under 10 s once the document is downloaded, whatever its length.
4. A reader killed at any point loses at most the page it was reading. The next `fetch` continues.
5. No page is reported as read that is not, and no quote from an unread page is refused as absent (§III.B.3).
6. A page the window cuts says so in the fetch summary, in the page's facts and beside its text.
7. On each of the five targets a real scan is fetched, read and cited in CI.
8. `git grep -i tesseract` finds nothing outside `plans/`, `run-archive/`, `research/` and test data that quotes the word.
9. While any page of a scan is unread, no citation of it is recorded without a quote, and no lens records `absent` from it.

### 4. Forks, ruled by gblock

- **The direction** (2026-12-30), after the public benchmark: "Yeah. Move."
- **Order** (2026-12-30): "We can do quality passes and see if we can increase token counts after". Our reading: the
  move ships with the published file as it is, and the larger window, the 256-token route and the rest of §I.6 come
  after it.
- **Tesseract is removed**, not kept as a backup (2027-01-01, a picked option, so the words are ours).
- **A scan is read in the background**, and `fetch` returns at once (same).
- **The model is downloaded on the first scan**, not at install (same).

**Open, gblock's:** whether the downloaded library and model may run outside the sandbox. The bench ran both only in gVisor
with no network. gVisor is Linux only, so macOS and Windows runs, any run on a developer's machine, and the product itself
are outside it. gblock's sandbox ruling of 2026-12-15 was for the conversion tools of `gte-small`, and does not settle this.
Parts A and C, and every item of Part 0 but the last, wait for the answer.

### 5. Decided here, and what would reverse each

- **The helper keeps the name `feov-ocr`.** It is the OCR helper, whatever reads. Its contents are replaced.
- **The prebuilt LiteRT-LM C library, loaded at run time.** Release v0.21.0 publishes `litert_lm_c_api-1.2.0.zip` with a
  library for each of our five targets. Building it ourselves needs Bazel, Rust, and Java on Windows. The library (38 to
  79 MB) is downloaded with the model, so an install grows by nothing. On Linux it needs glibc 2.27, so `feov-ocr` stops
  being a static executable there; `feov-embed` stays one. *Reversed by* Part 0 finding a target where it does not load.
  **Cost:** a musl system (Alpine) reads no scans, and says why.
- **One process, shared by every command of the user**, as `feov-embed` is: two would need 10 GB. On Windows, where helpers are not shared yet, the background reader holds its own, and a lock of the user's lets one document be read
  at a time.
- **The helper leaves after 1 minute without a page.** Loading takes 2.6 s against 47 s for a page, so staying longer
  saves little and holds 3.4 GB. `feov-embed`'s 10 minutes are not touched.
- **A page may take 10 minutes.** The slowest page in the bench took 216 s. LiteRT-LM has an open report of a hang on
  Android (#5289), so a bound is needed.
- **On Linux the helper tells the kernel to end it first when memory runs out** (`oom_score_adj` 1000, which a process
  may set for itself). Running out must cost a page, never the user's session.
- **Our own copy of the files.** The model comes from a third party's Hugging Face page and the library from a GitHub
  release; both are published once as a release of this repository and checked by sha256, as `gte-small` is.
- **Pages are drawn in colour at 144 DPI**, what the model's card and the bench use, and at most 11 inches on the long
  side (§II.4). The code that follows a scan's own resolution goes.
- **The reading keeps page headers and footers.** A quote can come from one.

### 6. Not in this plan: the quality passes

In the order their value is expected, each measured on the same 250 pages before it ships:

1. A file with a larger window. The converter fixes it at 4,096 tokens, so this is a conversion of our own. It removes
   the cut pages and is the condition for 2.
2. The 256-token route for dense pages: +0.9 points of character error overall, mostly tiny text. Its prompt alone is
   3,368 tokens for a letter page.
3. Table totals that do not add up, flagged. On our river table, 17 of 21 totals are wrong in every arm.
4. **Handwriting, flagged.** The model does not say: it tagged handwriting on 0 of 64 handwritten pages (*bench*,
   counted in its output), so a signal has to be found.
5. Pages scanned sideways. Tesseract's path turned them; this plan loses that until this pass.
6. A graphics processor. The library holds one path for it on every target; nobody has published a desktop result for
   this model.

## II. Technical Context

### 1. Versions

- LiteRT-LM v0.21.0 (2026-12-17, the latest), C API 1.2.0: `litert_lm_c_api-1.2.0.zip`, 136,488,313 bytes, sha256
  `798d425d570e70a2d505e64e22658cd7791cbc449259e2b40b15c0268faf03b7`. Not every release carries this zip.
- Model: `granite-docling-v2-500m-VL_int8.litertlm`, 988,353,440 bytes, sha256
  `124a596822b84e1ecce9c607737adac468af5974d773c582c079f32d1113e818`, Apache-2.0.
- Helper: C++ on `native/frame`. Client: Go, cgo off.

### 2. How the model is asked

From the bench (`lite.py`, `pages.py`), which reproduces IBM's own result to within 1 point:

- A page is cut into a grid of 512×512 tiles chosen by its shape and size, at most 32 (54 for a spread), plus the whole
  page shrunk into one more. Each tile is one image in a single prompt that names its row and column, and the prompt
  ends in `<doclang>`.
- Greedy: top-k 1. Output is DocLang, a tagged text with headings, tables, formulas and positions.
- The file's own prompt template sends one shrunken image and produces nonsense. The helper must set the template.

### 3. Traps in the C API (read in the v0.21.0 source; Part 0 observes each)

- The finish reason `stop` also covers reaching our own output limit. `max_tokens` means the window filled. So the
  helper sets no output limit of its own and treats `max_tokens` as **cut**.
- The thread count applies to the text part only. The image part always uses 4.
- A weight cache is written beside the model unless told otherwise.
- On Windows the model must be opened by path.

### 4. Why pages were cut, and the 11-inch rule

The window holds the prompt and the answer. Five of the seven cut typed scans have a PDF page of over 2,400 points, so
144 DPI draws a huge image, which takes more tiles: prompts of 2,721 to 3,646 tokens. Drawn at 11 inches on the long
side (1,584 pixels) they use the tiles of a letter page. This is computed, not run: Part 0 runs it. **Cost:** a sheet
that really is large, such as a newspaper page, is read smaller than it could be.

### 5. Same bytes again?

On one architecture, yes: 15 of 15 page views were identical across processes, thread counts and five CPU models, all
with AVX-512. Between x86 and ARM, words differ on 7 of 15. An older x86 CPU is not measured. The reading's identity
already names the target. It will name the model, the library, the helper and the Go code that prepares and converts.

## III. Proposed Changes (the spec)

```
plugins/frank-exchange-of-views/
  native/feov-ocr/main.cpp          [REWRITE]  loads the library and the model; one op: read a page
  native/feov-ocr/shim.cpp, shim.h, eng.traineddata   [DELETE]
  native/feov-ocr/PINS.txt          [MODIFY]   the library zip and the model, by sha256
  tools/internal/pageocr/           [NEW]      tiles, prompt, DocLang to text, identity
  tools/internal/modelfiles/        [NEW]      the download: one at a time, resumable, checked
  tools/internal/tessocr/           [DELETE]   its page corpus moves to pageocr/testdata
  tools/internal/fetchcache/        [MODIFY]   background reading; partial readings
.github/workflows/model-granite-docling.yml    [NEW]  publishes the files once
```

### Part 0: observe (a CI workflow on a branch of its own, never merged)

On each of the five targets, a small C++ program loads the library and reads the corpus pages. It answers:

1. Does the library load from a directory of its own, without anything else installed?
2. Do the multi-tile prompt and the finish reason behave as §II.2–3 say, from C?
3. Same text as the bench on Linux. Same bytes twice on macOS, Windows and an x86 CPU without AVX-512.
4. The 7 cut typed scans drawn at 11 inches: how many are read whole, and at what error?
5. Seconds a page outside gVisor. Memory with and without the weight cache, and the cache's size on disk.
6. Hashing the model: seconds. Ending a page half-way: does the process recover, or must it exit?
7. Does a background process started by a command outlive that command on Windows and macOS runners? This one runs only our
   own code, so it goes first and alone.

**It stops the plan** if a target fails 1 or 2. A failure of 4 goes to gblock with the numbers, because it changes what
"ship the file as it is" costs.

### Part A: the files, published once

A workflow modelled on `model-gte-small-litert.yml`, in the `model-release` environment gblock approves. It downloads the
model and the zip, checks both sha256, unpacks the five libraries, runs one page on each target with no network, and
publishes release `model-granite-docling-v2-500m-v1`: the model, five libraries, and the licence texts of both. No secret,
every action pinned by commit, `contents: write` in the publishing job alone.

### Part B: a scan is read in the background (today's engine)

Useful alone: pages become usable as they finish. It also lets Part C change only the engine.

**The rule it keeps.** Hooks and the workflow drive the tool; a seat reads its inputs and answers. So no seat is told to
poll. `fetch`, which a seat already calls for a source, starts the reader. Every command that touches the scan states which
pages are read, so a seat learns it from the answer it was getting anyway.

1. **`fetch`** caches the document, then starts `feov-record ocr read --sha <sha>` detached and returns. The summary
   gains three facts: pages in the document, pages read, and whether a reader is running. Fetching again reports the
   same facts, and starts a reader if none runs and pages are missing.
2. **One reader per document.** It holds an operating-system lock on a file beside the pages until it ends, however it
   ends. There is no process id and no state file. Each page's text and receipt are written as it finishes, as today.
3. **A reading is the pages read so far.** `reading.json` is no longer stored at the end; it is derived from the page
   receipts and the document's page count, so it cannot claim more than is on disk. Every reader of it changes:
   - A quote is looked for in the pages read. If it is not there and pages are missing, the refusal says that those pages
     are not read yet, and never that the source lacks the words.
   - Search covers the pages read and names the ones it did not cover.
   - **A citation with no quote is refused while pages are unread.** Today a scan nobody has read counts as a source with
     no text, and `cite` accepts it bare. Left alone, citing early would be the way round the quote check. A scan whose
     reading failed on every page still counts as having no text.
   - **`absent` is refused while pages are unread**, for the reason it is refused on an abstract today: silence in a part is
     not silence in the work. A page that failed or was cut does not refuse it: the answer names that page,
     and the lens can look at its image.
   - **What today's refusal of an incomplete reading protects** is that a part is not reported as the whole. The three rules
     above carry that duty, and a page whose text does not match its receipt is refused as now.
   - Recorded citations do not move. Each holds its own words, the text around them, its page and the hash of that page's
     text. Line numbers are counted in one page's text, named by its hash.
   - **`cite.ocr_text_sha` is removed.** It is the hash of the whole assembled reading, which now changes with every page. Its
     one reader is the evidence view, which prints it; `span_text_sha` names the page the words were found in. This changes
     a table, so **the epoch moves by one** and `feov-migrate` drops the column.
   - Meaning vectors are computed once when the reader ends, not after each page. A ranked search before that computes them
     for the pages read.
   - The assembled text file is rewritten after each page. A missing page holds one line saying it is not read yet. That
     line is in no page's own text, so it cannot be quoted.
4. **A page that fails** is recorded with its reason and the reader goes on. The next `fetch` tries failed pages again.
5. **`ocr pages` goes, and so does `--force`.** A seat draws a page with `render-page`; nothing else needs the images.
   `ocr read` draws and reads.
6. `--ocr=false` keeps its meaning.

### Part C: the engine swap

1. **The helper.** `dlopen` (on Windows `LoadLibrary`) of the library by full path, the calls of §II.2, one op: tiles and
   prompt in, DocLang, finish reason and token counts out. One row in the shared-helper table: 1 minute idle, 10 minutes a
   page, `min(8, half the CPUs)` cores.
2. **The download** (`modelfiles`). Into `os.UserCacheDir()/feov/models/<sha256>/`. The background reader does it, under a
   lock, so one runs at a time. An interrupted one continues. The file gets its name only after its sha256 matches. The
   fetch summary shows how much is there. Offline or refused: the reason is on the summary and the document stays cached.
   It is refused before it starts when the disk lacks the space.
3. **Preparing a page** (`pageocr`): the tile grid and the shrunken page, in Go.
4. **DocLang to text**: a parser that reads tags one by one and keeps what it does not know as text. Tables become `|` rows
   as today; a cell covered by a spanning one stays empty. Formulas are LaTeX between dollar signs. The model's output is
   kept beside the page as evidence.
5. **A page's facts** become: text hash, length, ink, drawn size, **cut** or not, tables, tokens in and out. Everything
   that described Tesseract's table rebuilding goes.
6. **What a seat is told.** The fetch page, `cite`, `render-page` and the constitutions say that a model read the page,
   that it can write fluent words and numbers the page does not hold, and that a number can sit in the wrong row. The
   duty to check the page image before verifying a quote from OCR text exists and stays; it is now the main guard.
7. **Gates.** The 13 corpus pages stay with their expectations. The gate becomes the error against a transcription of each
   page, one bound per page, because the bytes differ by architecture. The model is cached in CI. Expected cost: about 10
   minutes a target, as its own job, run when OCR code changes and nightly.
8. **Issues** to close or re-state once it merges, each checked against the new engine first: #1094, #1105, #1157, #1441,
   #1627, #1628, #1645, #1661, #1681, #1682, #1683, #1684, #1685, #1687, #1688, #1689, #1690.

### Consumer census

Run at `8a6ac38e1`, main's head when this was written. `X` is `':!plans' ':!run-archive' ':!plugins/frank-exchange-of-views/tools/internal/tessocr'`;
`FI` is `plugins/frank-exchange-of-views/tools/internal`.

**1. Who reads a reading.** `git grep -lE 'ReadReadingRecord|ReadingRecord\b|OCRTextPath|TextOrigin|readingComplete|AssembleReading'`, product
code, generated files and the enum's own declaration left out:

| File | Part B | Part C |
|---|---|---|
| `FI/cli/fetch.go`, `fetchsummary.go` | starts the reader; new facts | facts of C.5 |
| `FI/cli/ocr.go` | `pages` and `--force` go | text |
| `FI/cli/blue/cite.go` | bare citation refused while pages are unread; no `ocr_text_sha` | none |
| `FI/cli/lens/verify.go` | `absent` refused while pages are unread; a page not read yet is said to be so | none |
| `FI/cli/lens/renderpage.go` | same | draws at C's size |
| `FI/fetchcache/pageread.go`, `readscanned.go` | the reader, derived reading | engine, facts |
| `FI/fetchcache/pagelocate.go` | partial readings | removed-lines refusal goes |
| `FI/fetchcache/sourcelines.go` | `ReadingSha` goes; comment on `--force` | none |
| `FI/fetchcache/sourcevectors.go`, `sourcesearch.go` | unread pages named; vectors at the end | `AssembleReading` moves |
| `FI/fetchcache/pagerender.go` | none | the resolution policy goes |
| `FI/record/record.go`, `actjudge.go` | `record.go` stops requiring `ocr_text_sha` beside pages | none |
| `FI/record/evidenceview.go` | the field goes | none |
| `FI/record/migrate/` | drops the column (`remap.go`, `entries_test.go`) | none |
| `FI/seatprobe/build.go`, `scanned.go` | waits for the reading | facts |

`FI/report/assemble.go` prints a citation's page and reads no reading: no change.

**2. Who names the helper, the verbs or the package.** `git grep -lE 'feov-ocr|ocr (read|pages)|ocr_reason|ocr_engine_absent|tessocr|eng\.traineddata' -- . X`:
92 files. Beside those above:

| Files | Change |
|---|---|
| 22 agent definitions (the `evidence` JSON they print lists `ocr_text_sha`), the `manual` golden, `help_gen.go`'s sources | regenerated in B and C |
| `native/build.sh`, `native/feov-ocr/*` | C |
| `devcmd/corpusadd`, `devcmd/nativedigest` | C: the corpus tool writes transcriptions; the pins name the library and the model |
| `FI/nativehelper/` (`client.go`, `digest_gen.go`, `nativesrc`, 2 tests) | C |
| `.github/workflows/hooks.yml` | C: the corpus job |
| `scripts/check/gates.go` | C: the corpus gate's command and its skip reason |
| `scripts/internal/staticproof/*`, `scripts/staticproof` | C: `feov-ocr` on Linux links glibc; its allowed imports and size bound |
| `scripts/releaseassets/*` | C: the path scope names `tessocr`; asset names do not change |
| `docs/c-stack.md`, `docs/local-development.md`, `docs/setup-script.md` | C |
| tests in `FI/cli`, `FI/fetchcache`, `FI/seatprobe`, `FI/setup`, `releasegate/fuzz`, `doctor/native_fix_test.go` | with their subject |

**3. The word Tesseract.** `git grep -il tesseract -- . X`: 21 files. All are in the lists above except
`FI/vecembed/testdata/{len200,speed}.jsonl` and `research/2026-08-23_sleeper-service-plan/report.md`, which quote it and stay.

**4. Who carries `ocr_text_sha`.** `git grep -l ocr_text_sha -- . ':!plans' ':!run-archive'`: the agent definitions, the `manual` and
`plans` goldens, `schema.sql`, `evidenceview.go`, `record.go`, `record.proto` with its two generated files, and migrate's `remap.go`
and test; and by its Go name `cite.go` and three tests. All change in B.

**5. Text that describes the engine.** `record.proto`'s meaning for `ocr` ("deterministic, and it can misread"), `terms.json`,
`docs/citations-and-bibliography.md`, `docs/vocabulary.md`, `seat/help/cite.md`, `seat/help/render-page.md`: C, and the generated
copies with them.

## IV. Risk & Mitigation

| # | Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|---|
| R1 | A wrong number reads as right and is cited | high | high | C.6: the page image is checked before a quote is verified. Residue until the quality passes |
| R2 | The model takes the machine's memory | medium | high | one helper, 1 minute idle, ended first by the kernel on Linux; the weight cache if Part 0 shows it pays. macOS and Windows have no such order: residue |
| R3 | A seat works from half a document and does not know | medium | high | B.1 and B.3: every surface names the missing pages |
| R4 | The background reader is killed with its command | medium | medium | the next `fetch` continues; Part 0 item 7 |
| R5 | A page never finishes | low | medium | the 10-minute bound ends the helper; the page is recorded as failed |
| R6 | The library or the file disappears upstream | medium | low | our own release, by sha256. A third party disputes LiteRT-LM's licence upstream (#5203); not assessed, gblock should know of it |
| R7 | 1 GB on a slow or metered line | medium | low | only on a first scan; continues after a break |
| R10 | Two scans at once on Windows take 10 GB | low | high | the user's lock: one document at a time (§I.5) |
| R8 | CI slows down | high | low | its own job, cached, and only for OCR changes |
| R9 | Runs stop checking a source because its reading is slow | medium | medium | V.6 measures it in a real run |

## V. Verification Plan (the checklist)

1. Part 0's table, filled, in this plan, before Part C is written.
2. `unset $(env | grep -o '^FEOV_[A-Z_]*')`, then `go -C scripts run ./check`: 0 failed. `~/.qlty/bin/qlty check --upstream
   origin/main`: no issues.
3. New tests, each shown to fail without its code: a reader killed mid-document continues; two fetches start one reader; a
   quote from an unread page is refused as unread; the "not read yet" line cannot be quoted; a failed page does not stop
   the others; a bare citation and an `absent` are refused on a half-read scan; a
   migrated record opens without `ocr_text_sha`; a download cut in half continues and a wrong sha256 is refused; a cut page is reported; the DocLang parser
   on every output of the bench (253 files) without a loss of text.
4. Criteria 1 and 2 of §I.3 on the bench branch with the shipped helper.
5. **On real data:** fetch `https://math.dartmouth.edu/~carlp/PDF/paper25.pdf` (24 scanned pages) with the built binary on
   this machine: time to return, progress on a second fetch, a citation from page 1 while later pages are unread, a bare citation refused, kill the
   reader, fetch again, and a citation from the last page.
6. One research run in an isolated universe on a question that rests on a scan: the scan is cited and its page image
   checked, and the run does not wait on the reading.
7. The pull requests' CI by fail count on the final head, `release-fuzz` parts and tally included.
8. `/prosthetic-conscience:plan-audit`, two consecutive PASS verdicts, in two steps: Part B once item 7 of Part 0 is answered;
   Parts A and C once the rest of Part 0 is.
