// Package flags owns the CLI's vocabulary.
//
// A flag name is a WORD IN A LANGUAGE the seats learn once and reuse everywhere. Two
// meanings for one word is a defect even when each is individually sensible, because a
// seat generalises from the verb it learned first — and two words for one meaning is the
// same defect from the other side: it teaches that the concepts differ when they do not.
//
// The second half is the one that keeps growing back. "The exact span quoted out of
// blue/report.md, matched literally" was spelled four ways — --location, --claim, --old and
// --fix-old — and two of the five --location descriptions contradicted each other, one of
// them in the same file as the code that proved it wrong. It is --quote now, once.
//
// So: names are constants here, registration goes through the helpers here, and a verb
// cannot invent a private spelling without editing this file. The constant is not for the
// compiler's benefit; it is a chokepoint that makes divergence require a deliberate act.
// vocabulary_test.go closes the loop in both directions — every registered flag is declared
// here, and every declared one is registered somewhere.
//
// FLAG WORDS ARE NOT PAYLOAD KEYS. The keys are the event schema and move on their own
// schedule. Keep them free to differ: renaming a word a seat types is cheap, rewriting
// recorded history is not.
package flags

import "strings"

// Flag names. One constant per word in the vocabulary.
const (
	// Seat context, on the root as persistent flags.
	Run    = "run"
	SeatID = "seat-id"
	// For names WHOSE surface to render, on the operator's `manual`. A seat cannot render its own
	// — the verb is not on a seat surface, because the seat is handed what it prints — so the
	// generator that writes a seat's constitution names the seat here.
	For = "for"

	// Occasion names WHAT A SITTING WAS CONVENED TO DO, on `register`. The bench is one seat
	// asked four different questions, so its seat id cannot say which sitting this is and the
	// engine tells it. Every other seat's id already says; passing it there is refused.
	Occasion = "occasion"

	// The event-schema epoch this binary writes, printed alone so `setup` can compare it
	// with the plugin's without recovering a number from prose.
	Schema = "schema"

	// Output format, on the root as a persistent flag: --json emits a structured
	// result (and structured errors) for machine consumers; the default is human text.
	JSON = "json"

	// The prose payload — one word, and one spelling, for the reasoning a seat argues from.
	// Every prose argument a verb records lands here: an argument, a ruling's grounds, a
	// spot-check's findings. (It had a file/stdin twin; flags.Prose says why it went.)
	Reason = "reason"

	// Identity and reference.
	ID  = "id"
	IDs = "ids"
	// Areas names the lens seats whose area a spot-check read the changes against — the plan's
	// stale areas.
	Areas = "areas"
	// Bearing is what each change behind that area's pin bears on for its lens: one word for each, in
	// the order the changes were delivered.
	Bearing = "bearing"
	Key     = "key"

	// Quote is THE EXACT TEXT, quoted out of blue/report.md and nothing else, matched
	// literally. Every verb that addresses a span of the report takes it: cite and compute
	// splice an anchor there, mint says the defect lives there and anchors its gap, edit
	// replaces it — or, replacing a whole sentence with nothing, cuts it and its anchors. A section heading prepended to it makes it match
	// nothing, which is why the four words this replaced could not all be right.
	Quote = "quote"
	// New is what that span should BECOME — blue applying an edit, red proposing one.
	// Paired with --quote everywhere.
	New = "new"

	// The citation axis. --url is the source a `fetch` reads, a `blue cite` anchors and a
	// `lens verify` reads for a sentence; --title is the human name it carries
	// into the composed bibliography. A source is named by these two, everywhere.
	URL   = "url"
	Title = "title"

	Format = "format" // operator output selector
	// Sitting names WHOSE sitting a diagnostic is about, and is deliberately not --seat-id:
	// that one says who is ASKING and selects the tree the command is even on.
	Sitting = "sitting"
	// Trajectory is the captured transcript a diagnostic reads. The record says what a seat
	// WROTE; only the trajectory says what it was SHOWN.
	Trajectory = "trajectory"

	// Window sizes `show report --quote`'s sibling read `--anchor <id> --window N`: how many
	// paragraphs of content either side of the anchor a live read carries.
	//
	// The address is --anchor, never a line number: the report is edited every epoch, so a
	// line captured in round 2 points at different text in round 3. Line numbers come back
	// as OUTPUT, for saying what you read.
	Window = "window"

	// Answers is an act's PROVENANCE: the gap id it is a response to. A distinct word from
	// --id (which names the gap an act is ABOUT) because the relation differs.
	//
	// It exists because the link was a CONVENTION: 19 of 26 edits in one smoke happened to
	// open --reason with the gap id, and 7 did not. Prose that usually carries a fact is not
	// a join key.
	Answers = "answers"

	// Accept turns `blue edit` from an authoring act into an ACCEPTANCE: the tool supplies the
	// span and the replacement from the gap named by --answers, and blue supplies neither.
	//
	// A BOOL BESIDE --answers, NOT A FLAG CARRYING THE GAP ID. The gap already has a name on this
	// verb and a second one would be two words for one meaning — the defect this file's own
	// header declares.
	Accept = "accept"

	// THE BENCH'S ANSWERS TO A DOCKETING (#1695 §III.B14): a side of the docketing's pair, whose
	// statement the tool applies — red's or blue's, or lens against lens the filer's or the
	// minter's — the grade answer at grade movement, or a remand. No flag of the bench's chooses a
	// word or a grade.
	ForRaiser = "for-raiser"
	ForAuthor = "for-author"
	Keep      = "keep"
	Restore   = "restore"
	Remand    = "remand"

	// The raiser's closing states its text as a road: --quote with --new, or the anchor's --retire; NoText says
	// it states none, where every road it can state is refused.
	Retire = "retire"
	NoText = "no-text"

	// An inquiry's QUESTION: what it asks, holding no predicted result. Its own flag, not the prose
	// channel's --reason, because on the two acts of one inquiry --reason is the account of a fate.
	Question = "question"

	// An inquiry's ABSTRACT: what would be true if it pays off. Distinct from
	// --problem (a defect) and --reason (the argument for an act) because it is a forward
	// claim, and it is what makes a later abandonment checkable.
	Hypothesis = "hypothesis"

	// A question part's TEXT: the part of the question it names, as a reader of the subject asks it.
	// Its own flag, as an inquiry's question is: the part's coverage is recorded by another verb, whose
	// --reason is the account of that coverage.
	PartText = "text"

	// The computation axis. --dir is the bundle that settles a claim — the program and the files it
	// reads, run by the command after `--`; --cites names the METHOD
	// citation it applies — the source that says trial division decides primality. The method
	// is cited; the instance is computed.
	Dir   = "dir"
	Cites = "cites"
	// --variance is what holds across two runs of a computation that differed: the seat's statement
	// of the invariant, which is what makes a moving result evidence of anything.
	Variance = "variance"

	// Disposition and justification.
	//
	// As is the one word for "which value from a closed set describes what became of this" —
	// a closure's class, a bench disposition, a verification's outcome, a ruling, a run's
	// verdict, an inquiry's fate. Every set is closed, and each verb documents its own
	// through enumhelp.
	As = "as"

	// ExpectError says a computation's subject IS a failing command, so `blue compute` records the
	// environment error rather than refusing it. Without it, an error signature in a computation's
	// output is a refusal: two computations shipped as evidence in the 2026-08-23 plan run had run
	// from the wrong working directory, printed the shell's complaint, exited 0, and were cited
	// as re-runnable enumerations of something they never enumerated.
	ExpectError = "expect-error"

	// Confidence is how sure a seat is of a determination it just made — orthogonal to WHAT
	// the determination was (--as). One word, one question, and the question is "how sure are
	// you", never "how good is the source".
	Confidence = "confidence"

	// Bridge is what a `supports_with_bridge` reading bridged: a summary, a secondary citation, or a
	// near-restatement. Required with that outcome and refused with any other.
	Bridge = "bridge"

	// Grading. All four axes ARE their flag names, which is what lets a seat learn the
	// pattern from any one of them.
	Severity   = "severity"
	Likelihood = "likelihood"
	Impact     = "impact"
	Complexity = "complexity"

	// Class is what KIND of thing this is, from a closed set the verb documents: a gap's class
	// from the GapClass set, a petition's from a fixed four. Same arrangement as --as — one word,
	// a value space per verb.
	Class = "class"

	// Gap substance.
	Problem = "problem"
	Fix     = "fix"
	Check   = "check"
	// An amend's restatement of a gap's wording, each in the mint's sense: the Amend body's own field
	// names, so an amend's flag says which field of the gap it replaces.
	RequiredFix     = "required-fix"
	AcceptanceCheck = "acceptance-check"
	FixNew          = "fix-new"
	// CheckKind says what would SETTLE the acceptance check — read a document, run a
	// computation, or verify a source. It is what lets red demand evidence prose cannot fake.
	CheckKind = "check-kind"

	// Type is what a log entry ASSERTS — defect, request, friction. The operator
	// triages by filtering on it instead of reading every entry to find out which it was.
	Type = "type"

	// SourceSpan is the span a citation quotes FROM THE SOURCE'S TEXT — not --quote, which is the
	// report's sentence. The tool finds it once in the cached text and records where, the text
	// around it, and for OCR-derived text its page, so a seat never types a page. Page is the one
	// page image red checked, on `verify`, and the one page `render-page` draws.
	SourceSpan = "source-span"
	Page       = "page"
	// SourceLines is the peer of SourceSpan: lines of one of the source's texts, by number, and
	// TextSha the hash of the text they were counted in, both as `show source` prints them. Either
	// locator resolves to the same stored text; the citation keeps that, not the locator.
	SourceLines = "source-lines"
	TextSha     = "text-sha"

	// Via names WHICH BACKEND to reach a source through. The strategies answer different
	// questions — an archive says what a page said on a date, an open-access lookup says whether
	// a legal copy exists, a metadata lookup says only that the source exists — and choosing
	// wrongly is how a run cites a landing page believing it read a paper.
	Via = "via"

	// At bounds an archive lookup to a date (YYYYMMDD): the latest capture at or before it. A
	// priority question needs the FIRST time a thing was visible, which "closest to now" can
	// never answer.
	At = "at"

	// About names WHAT a gap is anchored to when the thing it names is not on the page — a
	// section that is missing something, an inquiry whose stated reason you are arguing
	// against, an anchor whose check failed. AboutKind says which.
	About     = "about"
	AboutKind = "about-kind"

	// CarriedFrom is the epoch a carried closure restates.
	CarriedFrom = "carried-from"

	// Closure evidence: who checked it, with what, against what. NOT --anchor-*: --anchor is
	// a document anchor id everywhere else in this vocabulary, and a seat that learned it
	// there read these as anchors too.
	VerifiedBy      = "verified-by"
	VerifiedWith    = "verified-with"
	VerifiedAgainst = "verified-against"

	// Anchor is the DOCUMENT anchor — the id inside a `<!--cite:c-…-->`, `<!--gap:G-…-->` or
	// `<!--computation:K-…-->` token — naming a place in the report by identity rather than by
	// quoting it. Where --quote says the text, this says the marker.
	//
	// Two verbs take it and each narrows the CLASS it accepts, which is the per-verb
	// validator's job rather than a second word's.
	Anchor = "anchor"

	// Match is the selector's REGEX half. Its literal half is Quote, deliberately the same word the
	// acting verbs take for a span of report text: one concept, one name. See cli/seat/selector.go
	// for why the pair exists rather than one flag with a toggle, and why the verbs differ on what a
	// MISS means rather than on what the value is called.
	Match = "match"

	// Search is ranked top-K hybrid (BM25 + dense vector) retrieval, on the report and the cached
	// sources only. It is not a third selector: --match and --quote return every matching entry,
	// --search returns a cut ranked list, so it is refused beside either.
	Search = "search"

	// The bench's vocabulary. Binds is the addressee of granted relief — set on a RULING,
	// never on the filing. What a petitioner asks for and what the bench orders are different
	// facts, and only the second binds anyone.
	Binds      = "binds"
	Principle  = "principle"
	Tension    = "tension"
	ReviewFlag = "review-flag"
	// Settled and ReopensOn are what a ruling BARS and what would undo it — the two things a
	// losing party needs and a disposition cannot supply (#502).
	Settled   = "settled"
	ReopensOn = "reopens-on"
	// Final is ReopensOn's assertable empty case, on the `friction --none` pattern: "nothing
	// would reopen this" is a positive answer to the question, not a skipped field.
	Final = "final"
	// Direction is a remand's: the research its one more exchange owes. A remand closes nothing,
	// so it answers neither ReopensOn nor Final.
	Direction = "direction"
	Relief    = "relief"
	// Lens is the lens an upheld ruling on the chair's withheld PASS names to audit its area.
	Lens = "lens"

	// Blue's process record.
	Method = "method"

	// The operator `setup` command: it builds a research run's blackboard. Operator flags,
	// not seat-verb payload keys.
	Topic          = "topic"
	Bulk           = "bulk"
	Judgment       = "judgment"
	Seat           = "seat"
	SkipModelCheck = "skip-model-check"
	Cite           = "cite"
	Lanes          = "lanes"
	// The run's terms (plans/roundless.md §III.B.2, §III.B.2.2).
	K          = "k"
	KMax       = "k-max"
	MaxEpochs  = "max-epochs"
	BinDir     = "bin-dir"
	RunID      = "run-id"
	ScriptPath = "script-path"

	// The operator `take-over` command: the session that leads a live run, named so a run is never
	// taken from a lead the caller did not name.
	FromSession = "from-session"

	// The operator `ocr` command: rasterise a document with no text layer so a seat can read
	// it (#644). --sha names a document ALREADY in the run cache, which is why there is no
	// --url here: ocr never fetches, it operates on what fetch already stored.
	Sha   = "sha"
	DPI   = "dpi"
	Force = "force"
	// OCR sits on `fetch`, where it is ON by default: a PDF with no text layer is read
	// automatically — by the local engine, in seconds — rather than handed back as a dead
	// end with two more commands a seat has to already know about. --ocr=false is the
	// operator saying "cache it unread".
	OCR = "ocr"

	// The operator `scorecard` command: narrows its print to one card — red, blue or bench.
	Card = "card"

	// The operator `dashboard` command. --watch regenerates on a timer; --now injects the
	// clock (test determinism); --serve hosts it over HTTP, rendered fresh per request.
	Watch = "watch"
	Now   = "now"
	Serve = "serve"
)

// All is the declared vocabulary, enumerated.
//
// Go cannot reflect over constants, so the only way a test can ask "is every registered
// flag a declared one, and does every declared one get registered" is if the set is
// listed. Both questions are asked in internal/cli/vocabulary_test.go, and the second is
// what would have caught this package's first day, when 20 of 24 constants were orphans
// and the CLI spoke a vocabulary this file did not describe.
func All() []string {
	return []string{
		Run, SeatID, For, Schema, JSON,
		Reason,
		ID, IDs, Areas, Bearing, Key, Quote, New, Answers, Accept, URL, Title, Format, Window,
		Sitting, Trajectory,
		As, Confidence, Bridge, Occasion,
		Severity, Likelihood, Impact, Complexity,
		Class,
		Problem, Fix, Check, RequiredFix, AcceptanceCheck, FixNew, CheckKind, Type, SourceSpan, SourceLines, TextSha, Page, Via, At, About, AboutKind, Question, Hypothesis, PartText, Dir, Cites, Variance, ExpectError,
		CarriedFrom,
		VerifiedBy, VerifiedWith, VerifiedAgainst, Anchor, Match, Search,
		Principle, Tension, ReviewFlag, Relief, Binds,
		Settled, ReopensOn, Final, Direction, Lens,
		ForRaiser, ForAuthor, Keep, Restore, Remand, Retire, NoText,
		Method,
		Topic, Bulk, Judgment, Seat, SkipModelCheck, Cite, Lanes, K, KMax, MaxEpochs, BinDir, RunID, ScriptPath, FromSession,
		Card, Watch, Now, Serve,
		Sha, DPI, Force, OCR,
	}
}

// ClosedForm reports whether a flag's value is drawn from a closed or machine-checked form rather
// than composed in words: an id, key, slug, enum, path, URL, date, number, model name or seat.
// Such a value has no business carrying a backtick, so its verb needs no quoting rule for it.
//
// Every OTHER string flag is free text and must be registered through Text, which attaches the
// rule. The line is drawn by what the value IS, not by how long it usually is: --title and --about
// are short, but a source's title and a section heading are words, and words can carry a backtick.
// --verified-with names a tool or a command, which is exactly where a backtick turns up.
//
// The set is the refusal: TestEveryFreeTextVerbShowsTheQuotingRule fails a string flag registered
// the plain way whose name is not here, so a new flag is classified by whoever adds it.
func ClosedForm(name string) bool { return closedForm[name] }

var closedForm = map[string]bool{
	Run: true, SeatID: true, For: true, ID: true, Key: true, Class: true, Anchor: true,
	Format: true, URL: true, At: true, Via: true, Dir: true, VerifiedBy: true,
	VerifiedAgainst: true, CarriedFrom: true, Sitting: true, Trajectory: true, Sha: true, SourceLines: true, TextSha: true,
	Bulk: true, Judgment: true, Seat: true, Cite: true, Lanes: true,
	BinDir: true, RunID: true, ScriptPath: true, FromSession: true,
	Card: true, Occasion: true, Lens: true,
}

// ForPayloadKey maps a stored payload key back to the flag a seat types to set it.
//
// The two are NOT the same word and must not be derived from each other. Validation used to
// build its error message by replacing the first underscore with a hyphen — gap_id became
// "--gap-id" — which was true until the surface renamed that flag to --id. The message then
// taught a spelling the parser rejects, and a wrong one costs a whole turn.
//
// Unknown keys fall back to that transform: a payload key with no flag is one a verb sets
// internally, and the hyphenated form is the best available guess for a field a seat cannot
// type anyway.
//
// LIMIT, stated because it is easy to over-trust this: the map is GLOBAL and payload keys
// are NOT globally unique. A caller on a verb-specific key needs a per-verb lookup, not
// another line here — adding one would make this function quietly wrong for the other verb.
// FlagForPayloadKey is ForPayloadKey with the MISS reported rather than papered over.
//
// ForPayloadKey falls back to hyphenating an unknown key, which is right when the tool is naming a
// field in its own message — a best guess beats nothing there. It is WRONG for a caller deciding
// whether to make a suggestion at all: a hyphenated guess presented as "the flag you want" teaches
// a spelling the parser rejects, which is the defect that map was built to stop.
//
// Measured on the 2026-09-20 smoke: a lens typed `--complexity_cost` at `mint` TWELVE times. That
// is the key the record stores, shown to the seat in the gap's own JSON before it mints; the flag
// is --complexity. The translation was already in this file and was consulted only when the TOOL
// names a field, never when a SEAT does.
func FlagForPayloadKey(key string) (string, bool) {
	name, ok := payloadFlag[key]
	return name, ok
}

func ForPayloadKey(key string) string {
	if name, ok := payloadFlag[key]; ok {
		return name
	}
	return strings.ReplaceAll(key, "_", "-")
}

// Only the keys whose flag is a DIFFERENT WORD need an entry. review_flag, principle,
// tension and the rest are spelled by the fallback and would be noise here.
var payloadFlag = map[string]string{
	"gap_id":        ID,
	"disposition":   As,
	"outcome":       As,
	"status":        As,
	"closure_class": As,
	"verdict":       As,
	"soundness":     As,
	// Every span a verb addresses in blue/report.md is typed as --quote; the schema keeps the
	// key that says WHICH span it is.
	"location": Quote,
	"claim":    Quote,
	"old":      Quote,
	"fix_new":  New,

	"acceptance_check": Check,
	"complexity_cost":  Complexity,
	"anchor_seat":      VerifiedBy,
	"anchor_tool":      VerifiedWith,
	"anchor_target":    VerifiedAgainst,
	// Every prose payload key funnels through the one --reason flag. The keys stay distinct in
	// the event schema — a dispute stores `evidence`, an opinion `rationale`, a close `prose`
	// — while the WORD a seat types is `reason`.
	// An inquiry's `question` is typed as --question.
	"question":  Question,
	"prose":     Reason,
	"text":      Reason,
	"evidence":  Reason,
	"rationale": Reason,
	"opinion":   Reason,
	"statement": Reason,
	"basis":     Reason,
	"notes":     Reason,
}

// Canonical descriptions. The same word gets the same explanation wherever it appears — the
// audit that produced this file found --file described two ways and --id three ways, which
// teaches a seat that they might be different things.
const (
	// DescReason says nothing about quoting: every page with this flag also carries ProseFooter,
	// attached by Text, and a second copy of the heredoc rule on the same page is the repetition it
	// would be.
	DescReason = "your THINKING for this act, not your process — why you graded, closed, ruled or edited as you did; it is the substance the other side answers. " + ReasonNotProcess

	// ReasonNotProcess is the half of DescReason every prose field shares, including the verbs whose
	// prose is an artifact rather than an argument (seat.reasonIs).
	ReasonNotProcess = "The record already holds WHAT you did, in order, so do not narrate the verbs you ran"

	// ProseFooter is the quoting rule, stated ONCE and attached by Text to the help of every verb
	// that takes a free-text flag — so it is on the page a seat reads before the write, without a
	// hand-typed copy per page and without naming a flag (a help detail never restates what cobra
	// prints; this names the shell, not the tool).
	//
	// It covers EVERY free-text value, not only the prose channel: --quote, --new, --problem,
	// --check and the rest pass through the same shell, each registers through Text, and a
	// PreToolUse deny refuses a command carrying a backtick the shell would run (internal/hookgate)
	// with this same instruction.
	ProseFooter = `FREE TEXT AND THE SHELL. Bash RUNS a backtick inside double quotes before this tool sees
your text, and records whatever the command printed — or nothing — in its place. Pass every
free-text value by capturing it first with a QUOTED heredoc, then give the flag the variable:

  X=$(cat <<'EOF'
  your text — backticks, apostrophes and $ signs are all literal here
  EOF
  )
  … "$X"`

	// DescQuote is the whole contract of --quote, and it is stated once because it was the
	// contradiction: quote the text and NOTHING else. A section heading, a dash or a pipe
	// prepended to it makes the match fail, and the match is what places the anchor.
	//
	// The last sentence names --reason, so a verb with no prose channel, or whose --reason the
	// report prints, takes DescQuoteAlone: help that sends a seat to a flag the page does not list
	// is a dead flag in the making, and a section name in printed prose is a seat's note in the report.
	DescQuoteAlone = "the EXACT report text, verbatim and NOTHING else — no section heading, dash or pipe: the whole string is matched against the report, so anything prepended matches nothing"
	DescQuote      = DescQuoteAlone + ". Name the section in --reason, where prose belongs"
	DescAccept     = "take the raiser's stated text on gap G EXACTLY as recorded — its mint's prescription, or the pair its closing states: the G- id of the gap; the edit answers it, so you pass no --answers. The tool supplies --quote and --new, so you pass neither. Under a docketing it is your concession, ending the docketing and your proposal on the gap with no ruling; refused under grade movement. --reason is still required — it is your argument for accepting. Refused when the raiser states no concrete text"
	DescKey        = "your own stable handle, any word you choose: a repeat under the same handle returns the first result instead of acting twice"
	DescURL        = "the source's http/https URL — fetched once and cached, so both sides read the same bytes. " + DescURLQuoting
	// DescURLQuoting is on every flag that takes a URL. A URL carries characters the shell reads as
	// syntax, and the shell refuses the line before the tool runs, so no refusal of the tool's can
	// teach it: two seats on the 2026-10-17 smoke each lost a call to --url .../wiki/91_(number).
	DescURLQuoting = "Single-quote it: ( ) & ? and ; are shell syntax unquoted, and the shell refuses or splits the command before this tool sees it"
	DescTitle      = "the source's name, as it appears in the composed bibliography"
)
