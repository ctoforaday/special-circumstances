// Package sittinghook is the SubagentStart/SubagentStop hook logic: decide whether this event is a
// seat's sitting in a live run, and if so hand the write to a separate process — and, on the opening
// end, deliver to the seat what that process rendered for it.
//
// IT LINKS NOTHING EXPENSIVE, and that is the whole design rather than a detail. These hooks fire
// far more often than they write:
//
//	SubagentStop fires at the MAIN AGENT'S TURN END as well as at a seat's return — 19 seats
//	against 50 turn ends in one measured session (plans/hook-surface-spike.md §7a) — and it fires
//	in EVERY session, including every session with no run at all.
//
// A hook that linked internal/record would pay a SQLite driver's init() and every protobuf
// descriptor on all of those, to discover it had nothing to write. Measured on this binary: 3.555
// ms and 13.06 MB with the record linked, against 1.189 ms and 2.94 MB without. That is #684 F2's
// defect exactly, on a different event, and #734 had just finished removing it from the PreToolUse
// hook when this was written.
//
// So the cheap facts are checked here — is there an agent type, is there a run — and the expensive
// process is spawned only once both are true. Roughly 38 times in a run, and never in a session
// that is not running a debate.
package sittinghook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/hookgate"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/runlive"
	"github.com/ctoforaday/special-circumstances/shared/hookcore"
)

// writerName is the binary that owns the write. It sits beside this hook in the plugin's libexec
// directory, which is how it is found: a hook behaves the same before `setup` has run and after.
const writerName = "feov-sitting-write"

// THE PHASE STRINGS ARE REPEATED HERE RATHER THAN IMPORTED, and that is deliberate in a way worth
// stating, because it looks like the duplication this codebase refuses everywhere else.
//
// sittingwrite owns these values. Importing them costs this package sittingwrite's entire graph —
// internal/record, a SQLite driver, every protobuf descriptor — for two string constants that are
// never read back here, only passed on the command line. That is the #684 F2 defect in miniature:
// nobody adds a heavy dependency, they add a convenient one, and the weight arrives behind it.
// Measured on this very binary during this change: importing the type took it from 1.189 ms and
// 2.94 MB to 3.555 ms and 13.06 MB, on an event that fires at every main-agent turn end in every
// session.
//
// The values cannot drift silently: TestThePhaseStringsMatchTheWriters asserts them against
// sittingwrite's own, from the test binary, where the heavy import costs nothing.
const (
	phaseOpen      = "open"
	phaseClose     = "close"
	phaseRefusal   = "refusal"
	phaseFailure   = "failure"
	phaseEnvelope  = "envelope"
	phaseAdmission = "admission"
	phaseNext      = "next"
	phaseQuestion  = "question"
	phaseOpening   = "opening"
	phaseReached   = "opening-reached"
)

// Refusal hands a call the PreToolUse hook denied a seat to the writer, and Failure a call of the
// seat's that failed; the writer logs each as the tool's entry under the seat the record binds the
// agent to — its latest register, or else its latest bracket where that names a seat.
func Refusal(runDir, agentID, text string) error {
	return toolEntry(runDir, phaseRefusal, agentID, text)
}

// Failure is Refusal's twin for a call that failed rather than one a hook denied.
func Failure(runDir, agentID, text string) error {
	return toolEntry(runDir, phaseFailure, agentID, text)
}

// Envelope asks the writer what the record answers the call returning the agent's envelope, input
// being that call's arguments. The PreToolUse hook denies the call with the refusal, or writes the read
// onto the call — onto the envelope the record supplied, where it supplied one.
//
// THE WRITER'S STDOUT IS THE ANSWER, kept even when the writer exits non-zero: it prints a refusal
// before it logs it, so a failed log reaches the caller as the error beside a refusal that still
// stands.
//
// engine is the harness answering the hook: on one whose hooks cannot yet deliver report text into a
// seat's context (Antigravity), the envelope is not held on report-text items.
func Envelope(runDir, agentID, engine string, input []byte) (hookgate.EnvelopeAnswer, error) {
	writer := writerPath()
	if writer == "" {
		return hookgate.EnvelopeAnswer{}, fmt.Errorf("%s is not beside this hook, so %s's envelope was not checked against the record", writerName, agentID)
	}
	cmd := exec.Command(writer, "-run", runDir, "-phase", phaseEnvelope, "-agent-id", agentID, "-engine", engine)
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(input), &stdout, &stderr
	runErr := cmd.Run()
	var answer hookgate.EnvelopeAnswer
	var decodeErr error
	if stdout.Len() > 0 {
		decodeErr = json.Unmarshal(stdout.Bytes(), &answer)
	}
	if runErr != nil {
		return answer, fmt.Errorf("%s: %v: %s", writerName, runErr, strings.TrimSpace(stderr.String()))
	}
	if decodeErr != nil {
		return hookgate.EnvelopeAnswer{}, fmt.Errorf("%s printed an answer that does not parse: %v", writerName, decodeErr)
	}
	return answer, nil
}

// Admission hands the writer a seat's envelope the harness accepted: the PostToolUse hook calls it
// when the call returning the envelope succeeded, and the writer records the admission.
func Admission(runDir, agentID string) error {
	writer := writerPath()
	if writer == "" {
		return fmt.Errorf("%s is not beside this hook, so %s's accepted envelope is not on the record as admitted", writerName, agentID)
	}
	if out, err := exec.Command(writer, "-run", runDir, "-phase", phaseAdmission, "-agent-id", agentID).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %v: %s", writerName, err, out)
	}
	return nil
}

// NextItem asks the writer what a seat is handed after any call of its: the PostToolUse hook passes the
// answer's text on to the seat, and "" is "nothing it was handed has changed".
//
// THE WRITER'S STDOUT IS THE ANSWER, and its stderr the hook record's, as on the opening end. Its
// exit status hookgate.ExitDeliveryHeld is hookgate.ErrDeliveryHeld: another of the seat's calls is
// handing the item; hookgate.ExitDeliveryStuck is hookgate.ErrDeliveryStuck: its report text cannot
// be delivered.
func NextItem(runDir, agentID, agentType, engine string) (hookgate.NextAnswer, error) {
	writer := writerPath()
	if writer == "" {
		return hookgate.NextAnswer{}, fmt.Errorf("%s is not beside this hook, so %s was not handed its next item", writerName, agentID)
	}
	cmd := exec.Command(writer, "-run", runDir, "-phase", phaseNext, "-agent-id", agentID, "-agent-type", agentType, "-engine", engine)
	var stdout, diagnostics bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &diagnostics
	if err := cmd.Run(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == hookgate.ExitDeliveryHeld {
			return hookgate.NextAnswer{}, fmt.Errorf("%s: %w: %s", writerName, hookgate.ErrDeliveryHeld, strings.TrimSpace(diagnostics.String()))
		}
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == hookgate.ExitDeliveryStuck {
			return hookgate.NextAnswer{}, fmt.Errorf("%s: %w: %s", writerName, hookgate.ErrDeliveryStuck, strings.TrimSpace(diagnostics.String()))
		}
		return hookgate.NextAnswer{}, fmt.Errorf("%s: %v: %s", writerName, err, strings.TrimSpace(diagnostics.String()+" "+stdout.String()))
	}
	var answer hookgate.NextAnswer
	if err := json.Unmarshal(stdout.Bytes(), &answer); err != nil {
		return hookgate.NextAnswer{}, fmt.Errorf("%s printed an answer that does not parse: %v", writerName, err)
	}
	return answer, nil
}

func toolEntry(runDir, phase, agentID, text string) error {
	writer := writerPath()
	if writer == "" {
		return fmt.Errorf("%s is not beside this hook, so what happened to %s's call is not on the record", writerName, agentID)
	}
	if out, err := exec.Command(writer, "-run", runDir, "-phase", phase, "-agent-id", agentID, "-entry", text).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %v: %s", writerName, err, out)
	}
	return nil
}

// sittingInput is the subset of the SubagentStart/SubagentStop payload this needs.
type sittingInput struct {
	AgentID   string `json:"agent_id"`
	AgentType string `json:"agent_type"`
	Cwd       string `json:"cwd"`
	// SessionID is the dispatching session's id, which decides whether the agent is a member of the
	// live run at all (runlive.InferRunDir): a run's members are the agents its lead session
	// dispatched.
	SessionID string `json:"session_id"`
	// AgentTranscriptPath is the finished seat's own transcript, resolved by the harness. It
	// arrives on SubagentStop and is empty on SubagentStart, which is correct: a seat that has
	// just been dispatched has produced no turns to read.
	//
	// PASSED THROUGH, NEVER READ HERE. This package's whole design is that it links nothing
	// expensive; parsing a transcript is the writer's job, in the process that already carries
	// the record.
	AgentTranscriptPath string `json:"agent_transcript_path"`
}

// Start records the moment the harness dispatched an agent.
//
// IT SPEAKS TO THE SEAT, and it is the only event in this plugin that may. The nine-firing loop §10
// of the hook surface spike measured is SubagentStop's: an emission there re-invoked the seat, its
// turn ended, the hook fired again, and the returned context was discarded every time. THIS EVENT IS
// THE OPPOSITE RESULT in the same section — one firing, and the marker arrives in the SEAT's own
// context. Verified three times: #500 and #507, and again 2026-09-25, where the injected marker
// landed as a hook_additional_context attachment on the seat's transcript and the seat returned it
// verbatim.
//
// THREE ENTRIES OF hooks.json ANSWER THIS EVENT, each in a process of its own, because each hook on the
// event has the harness's cap on additionalContext to itself: this one opens the sitting and hands the
// seat its work, Question hands it the question its run was asked, and Opening its first item of report text.
//
// WHAT THIS ONE SAYS IS THE SEAT'S WORK LIST (#1122), rendered by the writer this hands off to, and passed
// through here verbatim. Nothing in this package composes that text: a seat could not learn it owed
// nothing without asking, so the cheapest empty sitting was one call and never zero.
func Start(stdin io.Reader, stdout io.Writer, rec *hookfailures.Recorder) error {
	return handoff(stdin, phaseOpen, stdout, rec)
}

// Question hands a dispatched seat the question its run was asked: the second SubagentStart entry
// (`feov-subagentstart -deliver question`). It opens no sitting, so a dispatch writes one, and the writer
// hands an agent that is no seat of the run nothing.
//
// A TEXT THAT DID NOT REACH THE SEAT LEAVES NO MARK: a writer that failed, whatever it had printed or
// marked, and a response that could not be written (OnUndelivered), each take the mark back, and the
// seat's next call hands the question.
func Question(stdin io.Reader, stdout io.Writer, rec *hookfailures.Recorder) error {
	return handoff(stdin, phaseQuestion, stdout, rec)
}

// Opening hands a dispatched seat the first item of report text, where its work opens with it: the third
// SubagentStart entry (`feov-subagentstart -deliver opening`). It opens no sitting: the writer waits for the
// one Start opens.
//
// THE TEXT IS COUNTED AS HANDED AFTER IT WENT OUT, by a second run of the writer (OnDelivered): counting the
// last item records the delivery, which nothing can take back. Where the text did not go out, or could not
// be counted, the seat's first call hands the item.
func Opening(stdin io.Reader, stdout io.Writer, rec *hookfailures.Recorder) error {
	return handoff(stdin, phaseOpening, stdout, rec)
}

// OnDelivered registers f to run once what is written to w has gone out to the client, where w can say so
// (hookcmd.Run's response buffer can).
func OnDelivered(w io.Writer, f func()) {
	if r, ok := w.(interface{ OnDelivered(func()) }); ok {
		r.OnDelivered(f)
	}
}

// OnUndelivered registers f to run if what is written to w never reaches the client, where w can say so
// (hookcmd.Run's response buffer can).
func OnUndelivered(w io.Writer, f func()) {
	if r, ok := w.(interface{ OnUndelivered(func()) }); ok {
		r.OnUndelivered(f)
	}
}

// Stop records the moment that agent returned, and MUST stay silent — here the measurement is of
// this very event: nine firings for one seat, nothing delivered anywhere.
func Stop(stdin io.Reader, stdout io.Writer, rec *hookfailures.Recorder) error {
	// NO WRITER PASSED, WHICH IS THE OUTER OF TWO REFUSALS. handoff cannot emit for an event that
	// handed it nowhere to write, and it also refuses on the phase — see the emission site.
	return handoff(stdin, phaseClose, nil, rec)
}

// The stages a sitting hook can fail at. NEITHER of its events displays anything TO A HUMAN, which
// is a different question from whether either may speak to the SEAT: SubagentStart may and
// SubagentStop may not. A failure here therefore waits on the record for FEOV's only displaying
// event — PreToolUse — which a seat's next Bash, Read or envelope call fires.
const (
	StageInput         hookfailures.Stage = "sitting-input"
	StageWriterMissing hookfailures.Stage = "sitting-writer-missing"
	StageWrite         hookfailures.Stage = "sitting-write"

	// The question entry's own, so a work list handed well never clears a question that was not, nor the
	// reverse.
	StageQuestionInput         hookfailures.Stage = "question-input"
	StageQuestionWriterMissing hookfailures.Stage = "question-writer-missing"
	StageQuestionWrite         hookfailures.Stage = "question-write"

	// The opening text's own, for the same reason.
	StageOpeningInput         hookfailures.Stage = "opening-input"
	StageOpeningWriterMissing hookfailures.Stage = "opening-writer-missing"
	StageOpeningWrite         hookfailures.Stage = "opening-write"
)

// handing is what one phase's handoff is called on the failure record: its event, its stages, and what is
// lost where it fails; and whether it is an entry beside the one that opens the sitting.
type handing struct {
	event                       string
	input, writerMissing, write hookfailures.Stage
	lost                        string
	beside                      bool
}

func handingOf(phase string) handing {
	switch phase {
	case phaseClose:
		return handing{"SubagentStop", StageInput, StageWriterMissing, StageWrite, "sitting is not on the record", false}
	case phaseQuestion:
		return handing{"SubagentStart", StageQuestionInput, StageQuestionWriterMissing, StageQuestionWrite, "dispatch handed it no question", true}
	case phaseOpening:
		return handing{"SubagentStart", StageOpeningInput, StageOpeningWriterMissing, StageOpeningWrite, "dispatch handed it no opening text", true}
	}
	return handing{"SubagentStart", StageInput, StageWriterMissing, StageWrite, "sitting is not on the record", false}
}

// handoff is the decision. Everything it rejects, it rejects BEFORE spawning anything.
//
// NOTHING HERE CAN FAIL THE HOOK. A hook's job is to observe; a seat is not blocked because the
// bookkeeping failed, and an error returned from here would reach the harness as a failed hook on
// an event the seat cannot even see.
func handoff(stdin io.Reader, phase string, seat io.Writer, rec *hookfailures.Recorder) error {
	h := handingOf(phase)
	req := hookcore.Read(h.event, stdin)
	if !req.Parsed {
		errStr := "syntax error"
		if req.ParseErr != nil {
			errStr = req.ParseErr.Error()
		}
		rec.Fail(h.input, "the hook payload does not parse: "+errStr+" — this seat's "+h.lost)
		return nil
	}
	rec.OK(h.input)
	in := sittingInput{
		AgentID:             req.AgentID,
		AgentType:           req.AgentType,
		Cwd:                 req.CWD,
		SessionID:           req.SessionID,
		AgentTranscriptPath: req.AgentTranscriptPath,
	}
	if in.Cwd == "" {
		var p struct {
			Cwd string `json:"cwd"`
		}
		_ = json.Unmarshal(req.Raw, &p)
		in.Cwd = p.Cwd
	}
	// NOT A SEAT, AND THIS IS THE FILTER THE FREQUENCY ARGUMENT RESTS ON. Both halves are
	// required and for different reasons: no agent id means nothing to join a span to, and no
	// agent type means this is a main-agent turn boundary rather than a sitting. Without it a
	// run's sitting count reads about 3.6x its seat count, every extra one a turn end wearing a
	// seat's shape — and every one of them would have spawned a writer.
	if in.AgentID == "" || in.AgentType == "" {
		return nil
	}
	inferred := runlive.InferRunDir(in.Cwd, runlive.Caller{ID: in.AgentID, Type: in.AgentType, Session: in.SessionID})
	// WHICH RUN THE AGENT IS IN IS ONE FACT, and the entry that opens the sitting notes it for all.
	if h.beside && inferred.Dir == "" {
		return nil
	}
	if !h.beside {
		runlive.NoteMembership(inferred, rec, "its "+h.lost)
	}
	if inferred.Why.Fault() {
		// A marker that cannot be used is not "no run": it is a run whose seats' sittings are all
		// being dropped — and with two live runs, both runs' sittings. Only the fault shapes are
		// recorded; no marker and no live run are the ordinary shapes of a session, and stay silent.
		rec.FailIn(runlive.StageUnusable, inferred.MarkerDir, unusableDetail(inferred))
		return nil
	}
	if !h.beside && inferred.MarkerDir != "" {
		rec.OKIn(runlive.StageUnusable, inferred.MarkerDir)
	}
	if inferred.Dir == "" {
		return nil
	}
	writer := writerPath()
	if writer == "" {
		// A missing writer used to lose every sitting of the run with nothing said. It is the bootstrap window only until the fetch lands, and
		// the entry clears on the first sitting written after that — so a transient miss is shown
		// once, and a permanent one keeps showing.
		rec.Fail(h.writerMissing, writerName+" is not beside this hook, so "+in.AgentID+"'s "+h.lost)
		return nil
	}
	rec.OK(h.writerMissing)
	forSeat, err := spawn(writer, inferred.Dir, phase, in.AgentID, in.AgentType, in.AgentTranscriptPath)
	if err != nil {
		if phase == phaseQuestion {
			hookgate.TakeBackQuestion(inferred.Dir, in.AgentID)
		}
		rec.FailIn(h.write, inferred.MarkerDir, err.Error())
		return nil
	}
	said := len(strings.TrimSpace(string(forSeat))) > 0
	// THE QUESTION'S STAGE WORKED ONLY WHERE THE QUESTION WAS HANDED: the writer prints none for an agent
	// that is no seat of the run, and that says nothing about a seat's. THE OPENING TEXT'S worked once it
	// is counted as handed, below.
	if !h.beside || phase == phaseQuestion && said {
		rec.OKIn(h.write, inferred.MarkerDir)
	}
	// THE WRITER'S STDOUT IS THE SEAT'S — its work list, the question, or its opening text — and it is passed through
	// verbatim. This hook links nothing that can read a record (see the package comment and the hookgraph
	// allowlist), so the text is rendered in the process that already carries it and this one only delivers.
	//
	// NOTHING IS EMITTED FOR AN EMPTY PAYLOAD. A seat whose configuration seats several — a lane —
	// has no list to be handed, and an empty additionalContext would be a document saying nothing.
	//
	// THE PHASE IS CHECKED HERE AS WELL AS IN THE WRITER, and that is defence in depth rather than a
	// duplicated branch. Stop's silence is a contract whose breach costs nine firings of an event, and
	// the only thing enforcing it was a phase switch in a different process: a writer that started
	// printing anything on close — a diagnostic moved to stdout, a future phase — would have re-armed
	// the seat, and nothing here would have refused it.
	if (phase == phaseOpen || h.beside) && seat != nil && said {
		switch phase {
		case phaseQuestion:
			OnUndelivered(seat, func() { hookgate.TakeBackQuestion(inferred.Dir, in.AgentID) })
		case phaseOpening:
			OnDelivered(seat, func() {
				if _, err := spawn(writer, inferred.Dir, phaseReached, in.AgentID, in.AgentType, ""); err != nil {
					rec.FailIn(h.write, inferred.MarkerDir, "opening text reached "+in.AgentID+" and could not be counted as handed, so its first call hands it again: "+err.Error())
					return
				}
				rec.OKIn(h.write, inferred.MarkerDir)
			})
		}
		emitForSeat(req, seat, string(forSeat))
	}
	return nil
}

// emitForSeat writes the one document SubagentStart may return: additionalContext for the subagent
// that was just dispatched.
//
// MARSHALLED, NEVER FORMATTED. The work list is JSON inside a JSON string, and every quote, newline
// and backslash in it has to survive; a Sprintf of this shape would corrupt the first list that
// carried a quoted claim, which is every list that carries a gap location.
func emitForSeat(req hookcore.Request, stdout io.Writer, context string) {
	hookcore.Respond(req, hookcore.Response{
		AdditionalContext: context,
	}, stdout, os.Stderr, nil)
}

// unusableDetail says which fault the inference hit, because each is fixed differently.
func unusableDetail(i runlive.Inferred) string {
	return runlive.FaultDetail(i) + " — seats' sittings are not being recorded"
}

// spawn is a variable so the DECISION can be tested without a built writer on disk. What matters
// about this function is which events reach it and with what — that a turn end never does, that a
// session with no run never does — and asserting that through a real subprocess would test the
// exec plumbing instead of the filter.
var spawn = func(writer, runDir, phase, agentID, agentType, transcript string) ([]byte, error) {
	// WAITED ON, not fired and forgotten: a detached child can be killed when the hook process
	// exits, and a span silently missing one end is worse than a hook that took another
	// millisecond.
	//
	// ITS OUTPUT IS KEPT. This comment used to say the child's failure "reports to stderr" — and
	// Run() leaves exec.Cmd.Stderr nil, which Go connects to os.DevNull, so everything the writer
	// said was destroyed. The writer's failure is worth reading: the caller records it, and the
	// hook still writes nothing to its own stdout.
	args := []string{
		"-run", runDir,
		"-phase", phase,
		"-agent-id", agentID,
		"-agent-type", agentType,
	}
	// ONLY WHEN THERE IS ONE. SubagentStart carries no transcript, and an empty flag would make
	// the writer distinguish "not sent" from "sent empty" for no reason.
	if transcript != "" {
		args = append(args, "-transcript", transcript)
	}
	// STDOUT AND STDERR ARE SPLIT, and that is the change that makes this a delivery channel. They
	// were merged by CombinedOutput, which was right while the output was only ever a failure
	// report: now stdout is the seat's work list and stderr is the writer's diagnostics, and one
	// stray diagnostic line merged into the other would arrive in a seat's context as its work.
	cmd := exec.Command(writer, args...)
	var forSeat, diagnostics bytes.Buffer
	cmd.Stdout, cmd.Stderr = &forSeat, &diagnostics
	if err := cmd.Run(); err != nil {
		// BOTH STREAMS ON THE FAILURE PATH. The writer reports its faults on stderr, and anything it
		// had begun writing for the seat is evidence about the fault rather than a list.
		return nil, fmt.Errorf("%s: %v: %s", writerName, err,
			strings.TrimSpace(diagnostics.String()+" "+forSeat.String()))
	}
	return forSeat.Bytes(), nil
}

// writerFileName is the writer's name on this platform. It exists so the test that places a stub
// beside the test binary spells the name the same way this does — the two spelled it separately
// once, and the Windows leg failed while Linux passed, because only one of them added `.exe`.
func writerFileName() string {
	if runtime.GOOS == "windows" {
		return writerName + ".exe"
	}
	return writerName
}

// writerPath locates the writer beside this executable, or "" when it cannot be found — which is
// the bootstrap window before the hooks' fetch (or `doctor --fix`) has installed the binaries, and is a silence rather than
// an error for the same reason the shell guard in hooks.json is.
func writerPath() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(self), writerFileName())
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}
