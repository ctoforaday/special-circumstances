package record

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// WHAT THIS SEAT STILL OWES, ON THE READ IT ALREADY DOES.
//
// A seat had no way to know it was finished. Asked directly, the chair named a real mechanism —
// "the `verdict` command either succeeds or fails; if it fails the tool tells me what's blocking
// closure, and I iterate" — because `verdict` refuses over open MATERIAL gaps and unruled motions
// and enumerates them. Blue and the bench answered with things they cannot observe: "red agrees it's
// sound", "the bench has ruled". Those are other seats' future acts. A seat whose completion
// condition is someone else's next move cannot know it is done; it can only stop and hand over.
//
// The fix is NOT another verb. The first thing a seat does is read the board, and the view it
// reads can carry both halves — what is outstanding, and whether anything is. A `can-i-finish`
// command would be a second way to ask a question the first read should already answer, and this
// surface is large enough already.
//
// So the work list becomes the seat's own pending work. It was described as "the merge's
// shrinking working set", and every other role defaulted somewhere unhelpful: blue's default read
// was `changelog` — a record of what it had ALREADY done, handed to it before it had done
// anything.
//
// # Only duties that are enforced or recorded somewhere else
//
// Nothing here invents an obligation. Each one is refused at a write path (open material gaps and
// unruled motions block `verdict`; a `source` or `computation` gap cannot be closed on prose), is a stated
// record requirement (blue-respond's position, the bench's terminal outcome), or is enforced by
// dispatch (a seat whose sitting has not opened since the dispatch named it — no hook bracket and
// no register — is readied again; a chair that has not registered for its sitting is refused
// `dispatch next`). Inventing a duty here would make this view disagree with the gates, and a seat
// told it was finished by one surface and refused by another learns to trust neither.

// Duty is one outstanding obligation. It says WHAT is owed, and nothing about how.
//
// # The only page that instructs is the help page
//
// This carried a `how`: an invocation, flag by flag, for each way out. That is a hand-kept SECOND
// COPY of a surface the tool already generates, and it drifted exactly as a second copy does —
// the lens affordance told a seat to run `verify --key <k>`, a flag `lens verify` does not have,
// so the only instruction that duty ever handed over could not run. Nobody caught it because the
// affordance that produced it never fired — its join key was on no event: a dead path holding a
// wrong instruction, each hiding the other.
//
// A duty is STATE — this is owed, and here is why. `<verb> --help` is where the flags,
// their enums and their required-ness live, generated from the command that enforces them, so it
// cannot disagree with the write path. Naming the verb inside `what` is a pointer; naming its
// flags here would be the same second copy under a shorter name.
type Item struct {
	What string `json:"what"`
	// Blocks answers "is this what is stopping me closing" — the only distinction this list
	// draws, and it is drawn PER ITEM rather than by splitting the list in two.
	//
	// It used to be two lists: `outstanding`, which gated `complete`, and `available`, which was
	// documented as never touching it. The split was defensible one clause at a time — a duty
	// must be enforced at a write path, an affordance is not an obligation, and inventing duties
	// would make this view disagree with the gates. Its consequence was that a seat's completion
	// check could only ever see the mechanically-enforced half, so a petition, a
	// source reading and a re-run were not merely unlisted as owed: they were absent from the one
	// surface a seat consults to ask whether there is anything left. Three seats interviewed
	// about the verbs they never touched gave the same account of stopping — "the `outstanding`
	// array emptied" — and one named the mechanism exactly: "things off the list weren't
	// declined, they were invisible."
	//
	// So both halves are now on one list, and the honest distinction they were split to protect
	// survives as this field. `complete` still agrees with the gates, because it is computed from
	// the blocking items alone; nothing here invents an obligation. What changed is that work a
	// seat may do no longer has to be absent in order to not be owed.
	Blocks bool `json:"blocks"`
	// AnotherSeatClears marks a blocking item this seat's own act cannot clear: it is on the list
	// because it holds what the seat is working toward, and it is the board's state rather than
	// the seat's debt. Only the chair's list carries any — the PASS gate's blockers whose owner is
	// not the chair (Blocker.ChairOwned): an open material gap its minter closes, a ready lens, a
	// motion whose gavel is another seat's. Every other seat's blocking items are its own.
	AnotherSeatClears bool `json:"another_seat_clears,omitempty"`
	// Kind is what the item is, and Subject what it is about (itemkind.go): the item's identity as
	// fields, set where the item is built, so a reader keys an item without reading its sentence. A
	// seat's work arrives one item at a time keyed on them (QueueOf).
	Kind    ItemKind     `json:"kind"`
	Subject *ItemSubject `json:"subject,omitempty"`
}

// SittingJSON is the seat's work: everything open to it, whether the sitting is finished, and —
// on each item — whether that item is what is stopping it finishing.
type SittingJSON struct {
	Seat string `json:"seat"`
	Role string `json:"role"`
	// Complete is the answer to "may I end my turn". It is false whenever a BLOCKING item is
	// open, and a seat that ends anyway is ending against a stated list rather than in the dark
	// — which is the difference this exists to make.
	Complete bool   `json:"complete"`
	Open     []Item `json:"open"`
	// LastRead is a lens's pin as of this read — the head of its latest complete delivery of report
	// text, this sitting included (lastReadAt) — on the read it already does first. Present for every lens,
	// with an explicit kind — first, behind, unchanged, served or undispatched — never inferred from
	// an absent field; absent for every other role.
	LastRead *LastReadJSON `json:"last_read,omitempty"`
}

// sittingReads is what a seat's list needs beyond the stream and the gap rows to say whether its
// sitting can clear an item; a zero value reads every item as clearable.
type sittingReads struct {
	// unverifiable: why no check can reach an evidence anchor's sentence (unverifiableIn).
	unverifiable unverifiableFunc
	// frozen: why the freeze holds every remedy of blue's for an evidence anchor (frozenIn).
	frozen unverifiableFunc
	// frozenDemand: why the freeze holds the evidence a gap is owed (frozenDemandIn).
	frozenDemand unverifiableFunc
	// blueOut: the record is in the epoch that holds blue out under the run's terms (blueHeldOut).
	blueOut bool
	// closingsOnly: the seat sits for its closings alone — a party in the final epoch, or blue in the
	// epoch that holds it out (closingsOnlyFor) — so no act of its own but a closing lands.
	closingsOnly bool
	// found: the located readings (locatedReadingsAt), the reading debt's input, read on the list's
	// snapshot.
	found []locatedReading
	// parts: the question parts (questionPartsAt), read on the list's snapshot.
	parts []QuestionPartRow
	// wholeQuestion: the gaps minted about the question as a whole since its latest split
	// (wholeQuestionGapsOf), which blue-respond's question item lists.
	wholeQuestion []string
	// sat: what the folds take of the stored sittings (sittingAnswersAt), read on the list's snapshot.
	sat sittingAnswers
	// lastRead: a lens's pin as of the read (lastReadAt), and delivered: whether its latest sitting
	// holds its complete delivery (DeliveryThisSitting) — each asked for the seat whose list this is,
	// on the list's snapshot.
	lastRead  LastReadJSON
	delivered bool
}

// unverifiableFunc says why no check can reach an evidence anchor's sentence in the report as it
// renders now — the reasons `verify` and `reproduce` refuse on (LiveSentence) — or "" where one can.
// nil reads every anchor as checkable.
type unverifiableFunc func(anchor string) string

// undocketed is gaps without the ones a docketing or a proposal stands on, open or closed (the freeze, F9).
func undocketed(gaps []WorkGapState) []WorkGapState {
	out := make([]WorkGapState, 0, len(gaps))
	for _, g := range gaps {
		if !g.unruledDocket && !g.docketed {
			out = append(out, g)
		}
	}
	return out
}

// sittingOf computes what the given seat still owes on this record — the events carry every act,
// and the gap rows carry the view's answers (openness, the evidence debt) so no fold decides them a
// second time (plans/board-as-views.md wave 1c). ids are the events' row ids, aligned with evs: the
// PASS gate's lens condition compares recorded pins with the report head, both row ids, and the
// chair's list states that condition from the same fold the gate refuses from. reads is what
// WorkOfSeat reads beside the stream on its snapshot (sittingReads) — the stored sittings' and
// deliveries' answers among them: an item those reads say the sitting cannot clear is listed, and
// does not block.
func sittingOf(evs []*Event, ids []int64, win WindowIndex, gaps []WorkGapState, role, seatID string, reads sittingReads) SittingJSON {
	s := SittingJSON{Seat: seatID, Role: role, Open: []Item{}}
	if role == "lens" {
		ls := reads.lastRead
		s.LastRead = &ls
	}
	add := func(k ItemKind, sub *ItemSubject, what string) {
		s.Open = append(s.Open, Item{What: what, Blocks: true, Kind: k, Subject: sub})
	}
	may := func(k ItemKind, sub *ItemSubject, what string) {
		s.Open = append(s.Open, Item{What: what, Blocks: false, Kind: k, Subject: sub})
	}

	// THE AUDIT IS THE LENS'S WORK, AND IT WAS THE ONE THING THIS LIST DID NOT SAY.
	//
	// A lens is dispatched to find what is wrong with the report. That duty is not a gap, so it was
	// in no item, so `open` was empty and `complete` was true for a lens whose report had just moved
	// 116 rows. Measured on the 2026-09-23 run: the voice lens read `complete: true, open: []`,
	// went to the report anyway, and minted two real defects. A seat that cannot trust the work list
	// reads the rest of the surface to find the work — 531 `show` calls across two runs, 331 of them
	// a lens, and the list's own counterparty line told it to go read the board.
	//
	// It is NON-BLOCKING on purpose: finding nothing is a legitimate audit, so this must not hold the
	// turn open the way an owed register does. Present-but-not-blocking is what the Item.Blocks field
	// is for, and the audit is the work it was added to be able to express.
	if s.LastRead != nil {
		report := about(SubjectReport, strconv.FormatInt(s.LastRead.Head, 10))
		switch s.LastRead.Kind {
		case "first":
			may(ItemAudit, report, "audit the report in full — no sitting of yours before this one had it delivered to you, so the whole report arrives on your work list this sitting. "+ServedPinNote)
		case "behind":
			// THE ITEM STATES THE FACT AND POINTS AT THE DELIVERY; THE SEAT'S CONSTITUTION SAYS WHAT
			// THE DUTY IS. Which text this sitting delivers — the whole report, or the changes since the
			// pin with the lens's own gap passages — is the report-text item's to say (reportTextItems),
			// read off report_delivery; this item does not restate it, so the two never disagree. A
			// work list that argues with a MUST teaches a seat to weigh the two.
			//
			// IT SPEAKS OF BEFORE THIS SITTING because the kind is behind only until this sitting's
			// delivery completes: the delivery moves the field to served, and the item goes with it.
			// Measured before the field counted this sitting (#1565 and #1601 smokes): a lens that had
			// read the report was still told it was behind, re-read its work list, and filed the
			// contradiction as friction.
			may(ItemAudit, report, fmt.Sprintf("before this sitting, your pin — the head of the latest report text delivered to you in a sitting you sat through — is %d, and the report is at head %d: this sitting's audit is the report text your work list delivers you, the whole report where it owes you that and otherwise each edit since your pin, as the paragraphs it touched before and after, with your own gaps' passages. %s",
				s.LastRead.Pin, s.LastRead.Head, ServedPinNote))
		case "served":
			may(ItemAudit, report, fmt.Sprintf("this sitting delivered you its report text, cut at head %d, and the report is at head %d: the text delivered to you is this sitting's audit.",
				s.LastRead.Pin, s.LastRead.Head))
		}
	}

	// EVERY SEAT CLOSES THE LOG CHANNEL. Silence is not the empty case: an absent log reads the
	// same whether the sitting was clean or the channel went unused, and across eighteen recorded
	// sittings it was the second every time.
	//
	// ANY ENTRY DISCHARGES IT, and every surviving type asserts a problem, so the duty is to speak
	// when something is wrong rather than to speak at all.
	//
	// A SITTING THAT RECORDED NOTHING IS ALREADY THE CLEAN CASE, AND SAYING SO COSTS A COMMAND FOR
	// NO INFORMATION. The channel exists because silence is ambiguous — but that argument is about
	// a sitting that DID things and might have hit walls. A sitting with no acts at all is not
	// ambiguous: the hooks bracket it with sitting_open and sitting_close, both carrying the
	// agent's id and type, so that the seat ran is on the record whatever it did. Clean is derived
	// from what happened rather than asserted about it, which is the stronger of the two (#1089).
	//
	// Measured across eight runs: 48% of wakeups recorded nothing and still cost as much as the
	// productive ones — 46% of every command in the run.
	// THE SEAT'S OWN ENTRY IS WHAT THIS ASKS FOR. The tool now logs every refusal it gives a seat,
	// so "a log event this sitting" stopped meaning "the seat has spoken" — a refused call would have
	// closed the channel it exists to open. A sitting whose only events are refused calls recorded no
	// act and still met friction, so it is asked too.
	//
	// A SITTING THAT HAS NOT OPENED HOLDS NONE OF THIS. A seat dispatched and not yet registered, or
	// a chair the workflow came back to before its register, reads this list in a sitting the record
	// does not hold (the register items below say so), and the seat's latest stored sitting is the
	// one before it: a refused call, an entry or an act counted there belongs to the agent that sat
	// then. The seat is read as one that has not sat — nothing of its own filed, no refused call, and
	// no empty sitting to excuse the entry.
	d, owed := owedSitting(evs, win, seatID)
	hearing := owed && seatID == benchSeat && benchRegisteredSince(evs, win, d)
	var chairGroup DispatchGroup
	chairOwed := false
	if seatID == chairSeat {
		chairGroup, chairOwed = unopenedChairSitting(evs, win)
	}
	unopened := (owed && !hearing) || chairOwed
	var own, refused int
	recordedNothing := false
	if !unopened {
		own, refused = logsThisSitting(evs, win, seatID)
		recordedNothing = sittingRecordedNothing(evs, win, seatID)
	}
	if own == 0 && (refused > 0 || !recordedNothing) {
		// THE ITEM NAMES ONLY WHAT CAN BE FILED. It used to end "nor said that nothing blocked you",
		// which no type can say: `nominal` was retired when clean became DERIVED from having sat and
		// filed nothing (LogType's own comment carries the measurement — 40 of 40 and 42 of 42 entries
		// were nominal and carried nothing to act on). A seat reads this list as its duties, so the
		// half it could not discharge got filed under a word that means something else: 8 of 28 entries
		// in universe-m12 and 6 of 35 in m11 assert that nothing was wrong, six of them as `friction`
		// and one as `defect` — in the one field the operator triages the channel by.
		// NOT BLOCKING, and that is the fix rather than the wording. This item used `add`, so a seat
		// that recorded acts and hit nothing could not reach `complete` without filing an entry —
		// while the item said "nothing to report needs no entry". The mechanism overruled the text,
		// and seats padded the log to finish: on universe-m12 audit summaries and arguments about
		// other lenses' gaps, in the channel whose glossary says none of it is debate material.
		// FRICTION, NOT ONLY BLOCKAGE. The item said "a missing capability, a defect in the tooling or
		// an impediment", and on universe-m13 every seat read that as "something that stopped me" and
		// filed nothing across a dozen refusals, guessed flags and workarounds (seven interviews).
		if refused > 0 {
			may(ItemLog, nil, fmt.Sprintf("the log is open, and the tool has already recorded %d refused or failed call(s) of yours this sitting — your entry adds what only you know: what you expected, and where the expectation came from. Any other friction goes there too: a workaround, an act you set aside", refused))
		} else {
			may(ItemLog, nil, "the log is open — for anything that cost you a call, a guess or an act. A sitting where nothing cost you anything files nothing")
		}
	}

	// EVERY DISPATCHED SEAT OWES THE SITTING IT WAS DISPATCHED FOR, and this list says so by the
	// predicate dispatch reads (sittingFor): a seat a dispatch names whose sitting has not opened
	// since — no hook bracket, no register — has not sat. Dispatch enforces it — the lens's sitting
	// is not counted, the bench has not sat for the docketing, no exchange is counted for blue or
	// the minter — so the seat is readied again, epoch after epoch, until its sitting opens.
	// That covers every seat a dispatch names: the lenses, blue-respond and the bench.
	// A HEARING CAN SIT BEFORE THE BENCH'S DOCKET: a sitting already registered for its hearing owes
	// the docket's register to the NEXT sitting: a second register in this one is refused as a repeat,
	// so this sitting cannot clear it.
	if hearing {
		may(ItemRegisterOwed, nil, fmt.Sprintf("the dispatch against report head %d also convenes you for a sitting of its own you have not opened yet — this sitting is registered for its occasion, and the next is registered for the other", d.pin))
	} else if owed {
		add(ItemRegisterOwed, nil, fmt.Sprintf("you were dispatched against report head %d and no sitting of yours has opened since — this sitting is not on the record, and dispatch readies you again until it is; register for this sitting", d.pin))
	}
	// THE CHAIR OWES THE SAME REGISTER, AND NO DISPATCH NAMES IT, so the item above never reaches
	// it. A warm chair resuming its session registered once per run on every archived B run, and
	// read register's "first act at the seat" as a binding for its tenure; nothing on this list
	// said otherwise. Its sitting is known to have begun when a party has sat for its last
	// dispatch; where the hook's bracket opened it nothing is owed, and where none did `dispatch
	// next` — the chair's first act — refuses until the register lands, which is the enforcement
	// the rule at the top of this file asks of every item here.
	if chairOwed {
		add(ItemRegisterOwed, nil, chairRegisterOwed(chairGroup)+" — register for this sitting")
	}

	// A DOCKETED GAP LEAVES THE PARTIES' LISTS UNTIL IT IS RULED, APART FROM ITS CLOSING (ruled by gblock
	// 2026-10-31): the closing is the one act left to them, and it comes off the gate's list, which holds
	// every gap. Everything else this list says of a gap reads what is left.
	all := gaps
	if role == "blue" || role == "lens" {
		gaps = undocketed(gaps)
	}

	switch role {
	case "blue":
		// A live-answer demand prose cannot answer (recordpb.DemandClause): a `source` gap owes a
		// citation, a `computation` gap a computation, placed as its answer. The gap's minter
		// is REFUSED if it tries to close one unanswered, so an unanswered demand does not settle —
		// it carries into the next epoch.
		//
		// IT HOLDS THE SITTING ONLY WHERE THIS SITTING IS ENGAGED ON THE GAP, and until a recorded
		// act answers it there (gblock, 2026-10-24): an anchor placed as its answer, which ends the debt;
		// or a motion blue files on the gap, which puts the demand before its ruler. A cut that takes
		// the gap's marker out meets the demand (gap_refresh's met arm 4), so the gap is no longer
		// awaiting evidence and never reaches this item. Prose does not: an edit arguing the demand is
		// wrong leaves it owed.
		var engaged []string
		if e := engagedOf(evs, win, gaps, seatID); e != nil {
			engaged = e.GapIDs
		}
		moved := movedThisSitting(evs, win, seatID)
		for _, g := range gaps {
			if !g.AwaitingEvidence {
				continue
			}
			id := g.ID
			row, _ := recordsql.EvidenceTableOf(AnswerKindOf(g.CheckKind))
			what := " was minted --check-kind " + g.CheckKind + " and is owed a " + row.Noun + " placed as its answer; prose cannot close it: " + recordpb.DemandClause
			gap := about(SubjectGap, id)
			switch {
			case !slices.Contains(engaged, id):
				may(ItemAwaitingEvidence, gap, "gap "+id+what+" — this sitting is not engaged on it")
			case moved[id]:
				may(ItemAwaitingEvidence, gap, "gap "+id+what+" — your motion this sitting on it puts the demand before its ruler, and the lens's close stays refused until the demand is met")
			// OWED BUT FROZEN DOES NOT BLOCK (gblock 2026-11-23), as a failed check's remedy does not: where
			// the freeze refuses the citation or computation the gap is owed, no act of blue's places it
			// before the ruling; the gap still holds the PASS.
			case reads.frozenDemand != nil && reads.frozenDemand(id) != "":
				may(ItemAwaitingEvidence, gap, "gap "+id+what+" — "+reads.frozenDemand(id)+": it does not hold your sitting until that ruling; it still holds the PASS")
			default:
				add(ItemAwaitingEvidence, gap, "gap "+id+what)
			}
		}
		// A REMAND'S EXCHANGE HOLDS BLUE'S SITTING UNTIL BLUE ACTS ON THE GAP (remandItemsOf).
		if seatID == blueRespondSeat {
			s.Open = append(s.Open, remandItemsOf(evs, win, gaps, seatID)...)
		}
		// AN OPEN INQUIRY OWES BLUE-RESPOND A FATE EACH SITTING (inquirycheck.go): it holds the PASS
		// while it is open, so dispatch readies blue-respond for it, and the sitting cannot end with
		// one whose fate it has not recorded. A fate recorded this sitting clears the item. Where
		// blue's body failed to deliver an inquiry's research, the logic lens finds it wanting and
		// mints a gap about it, which reaches blue through the ordinary route.
		if seatID == blueRespondSeat {
			s.Open = append(s.Open, blueInquiryItemsOf(evs, win, seatID)...)
		}
		// THE SYNTHESIZER SETTLES EACH INQUIRY THE LANES LEFT OPEN (synthesizerInquiryItemsOf): a lane
		// whose result contradicts another lane's records it `underway` (requireLanesAgree), and the
		// synthesizer, which reads every part, is the seat that settles it.
		if seatID == synthesizerSeat {
			s.Open = append(s.Open, synthesizerInquiryItemsOf(evs, win, seatID)...)
		}
		// THE QUESTION'S SPLIT AND EACH PART'S COVERAGE ARE BLUE'S (questionpart.go): the frontier owes
		// the split, the synthesizer each part's coverage, blue-respond both while they hold the PASS.
		if castOfEvents(evs) != nil {
			s.Open = append(s.Open, blueQuestionItemsOf(seatID, reads.parts, reads.wholeQuestion)...)
		}
		// IN THE LAST EPOCH BLUE ANSWERS IN, A GAP OF ITS MINTED AFTER ITS DISPATCH OWES AN `engage`
		// (engagementsOwedOnTheWorkList): no later sitting of blue's answers it, so blue sits on it a
		// second time this epoch.
		if seatID == blueRespondSeat {
			if owed := engagementsOwedOnTheWorkList(evs, win, openOf(gaps)); len(owed) > 0 {
				var named []string
				for _, o := range owed {
					named = append(named, o.GapID)
				}
				add(ItemEngagementOwed, nil, "gaps of yours were minted after your dispatch, and no later sitting of yours answers them — "+strings.Join(named, ", ")+
					" — record `engage` on them, then name them in your envelope's engage: you sit on them again this epoch")
			}
		}
		// BLUE-RESPOND OWES ITS CLOSING ON EACH DOCKETED GAP (closingowed.go): the PASS gate's
		// blocker whose owner it is, the reading capture's record-parity audit holds it to, so this
		// list and that audit cannot disagree about which closing is short. A lane, the frontier and
		// the synthesizer are party to no dispute and owe none.
		//
		// IT OWES THE REMEDY OF A FAILED CHECK (failedcheck.go): the PASS gate's blocker, cleared when
		// the anchor leaves the report — by a retire of it, or with its sentence by a cut — or by
		// the fresh check blue's rewrite of the sentence leaves it owed.
		for _, b := range passBlockersOf(evs, ids, win, reads.sat, blockerGapsOfStates(all), freshMaterialOfStates(all), reads.found, reads.parts) {
			switch {
			case b.Kind == BlockerClosingOwed && b.Owner == seatID:
				s.Open = append(s.Open, b.asItem(b.WorkItem(), true))
			case b.Kind == BlockerFailedCheck && seatID == blueRespondSeat:
				// OWED BUT FROZEN DOES NOT BLOCK (gblock 2026-11-23): where the freeze refuses every remedy
				// of blue's, no act of blue's clears the item before the ruling, so it does not hold the
				// sitting or its envelope; it still holds the PASS, as the gate reads it.
				if reads.frozen != nil {
					if why := reads.frozen(b.Subject); why != "" {
						s.Open = append(s.Open, b.asItem(blueFailedItem(b)+" — "+why+": it does not hold your sitting until that ruling; it still holds the PASS", false))
						continue
					}
				}
				s.Open = append(s.Open, b.asItem(blueFailedItem(b), true))
			}
		}
	case "chair":
		// THE GATE'S BLOCKERS ARE THE BLOCKING ITEMS HERE, from the one list the gate refuses on
		// (passBlockersOf), so `complete` agrees with the gate and nothing here blocks what the gate
		// admits. Each item names the seat whose act clears it: an unruled petition still blocks a
		// chair PASS, and the chair is told whose answer it is waiting for.
		//
		// A gap's item stands in the gap's place on the board, and an open gap that holds nothing
		// is listed there too, as work that is not owed.
		blockers := passBlockersOf(evs, ids, win, reads.sat, blockerGapsOfStates(gaps), freshMaterialOfStates(gaps), reads.found, reads.parts)
		// EACH ITEM SAYS WHETHER THE CHAIR CLEARS IT, by the gate's own predicate (ChairOwned), so
		// the digest counts as the chair's debt only what the chair can clear.
		hold := func(b Blocker) {
			it := b.asItem(b.WorkItem(), true)
			it.AnotherSeatClears = !b.ChairOwned()
			s.Open = append(s.Open, it)
		}
		held := map[string]Blocker{}
		for _, b := range blockers {
			if b.Kind == BlockerMaterialGap || b.Kind == BlockerRemandOwed {
				held[b.Subject] = b
			}
		}
		for _, g := range gaps {
			if !g.Open {
				continue
			}
			if b, holds := held[g.ID]; holds {
				hold(b)
				continue
			}
			grade, _ := g.Severity.(string)
			s.Open = append(s.Open, gapItem(ItemNotMaterial, g.ID, "gap "+g.ID+" is open and not material ("+
				notMaterialBecause(g.ClassMaterial, grade)+") — it does not hold PASS; your PASS lists it by class with why it changes no reader decision"))
		}
		for _, b := range blockers {
			if b.Kind != BlockerMaterialGap && b.Kind != BlockerRemandOwed {
				hold(b)
			}
		}
		// THE SITTING AFTER AN OVERRULED POSITION OWES THE PASS (gblock, 2026-10-30, 2026-11-13;
		// positionheard.go): the bench's ruling binds, and a position here is refused.
		//
		// ANY OTHER SITTING OWES A VERDICT ONLY WHERE THE PASS IS THE CHAIR'S TO RECORD IN IT: this
		// sitting's plan permits the PASS, every blocker left being the chair's own. There the chair
		// owes the PASS or a position that withholds it, and either clears the item. Read off this
		// sitting's acts, never the run's: a sitting whose plan permits no PASS owes none.
		if id, owed := overruledVerdictOwed(evs, win); owed {
			add(ItemVerdictOwed, about(SubjectMotion, id), overruledVerdictItem(id))
		} else if passOrPositionOwed(evs, win) {
			// A LENS A re_ready BEARING READIED HOLDS THE PASS the plan permitted, and that plan no longer
			// stands (standingPlan): the act owed is asking again, never a position.
			what := "your plan permits the PASS: record it, or withhold it with a position"
			if slices.ContainsFunc(blockers, func(b Blocker) bool { return b.Kind == BlockerLensReady }) {
				what = "your plan permitted the PASS before a lens was readied: ask the record who sits again, so the plan your envelope carries sends for it"
			}
			add(ItemVerdictOwed, nil, what)
		}
	// THE LENS OWES THE PASS BLOCKERS IT OWNS: CHECKING A CITATION OR COMPUTATION IT OWNS
	// (anchorOwnerOf) THAT NO CHECK OF THE SENTENCE AS IT STANDS HAS REACHED, THE GAP ABOUT A CHECK OF
	// ITS THAT READ NOTHING OR JUDGED A COMPUTATION UNSOUND, THE CHECK OF A SETTLED INQUIRY IT OWNS
	// (inquiryOwner), AND ITS CLOSING ON A GAP OF ITS OWN THAT IS DOCKETED (closingowed.go). Beyond the two duties every seat holds above this switch (the log
	// channel, and the sitting it was dispatched for), each is a PASS blocker whose owner is that lens
	// (passBlockersOf), and dispatch readies the lens for it — so it qualifies under the rule at the
	// top of this file, and it is the kind table's own sentence.
	//
	// AN ITEM OF AN EDITED SENTENCE IS LISTED ONLY IN A SITTING THAT OPENED AFTER ITS EDIT. A sitting
	// already open when the edit landed cannot clear the item (anchorStanding.sinceEdit), so holding
	// that sitting open on it would hold it on work it cannot do; the next plan readies the lens, and
	// that sitting lists it.
	//
	// Nothing else blocks a lens. The acts a lens genuinely has open to it — reading a source
	// blue never cited, among others — come from availableOf and land on this same list carrying
	// Blocks:false: available work, none of it owed.
	case "lens":
		// A REMAND'S EXCHANGE HOLDS ITS MINTER'S SITTING UNTIL THE LENS ACTS ON THE GAP
		// (remandItemsOf): the other seat a remand readies, and the only one that may close the gap.
		s.Open = append(s.Open, remandItemsOf(evs, win, gaps, seatID)...)
		// A CLOSED GAP OF ITS OWN WHOSE ANSWERS HAVE ALL LEFT THE REPORT — retired, or cut with their
		// sentences (ruling Closures are history): news, never a blocker — the closure stands, and the
		// item says what a mint in answer would be. It reads the undocketed gaps: a docketing or a
		// proposal standing on the gap holds it off the list while it stands, as every other item
		// on a docketed gap is held.
		s.Open = append(s.Open, answersRetiredItems(evs, ids, win, reads.sat, gaps, seatID)...)
		// THE COMPOSED SOURCES THE VOICE LENS HAS NOT HAD (composedsource.go): not blocking, as the audit
		// is not — finding nothing in them is a legitimate audit — and listed until it sits through a
		// sitting opened after each, which is when the debt that readied it ends. A docketed gap is
		// before the bench, and composedSourcesOf leaves it out.
		s.Open = append(s.Open, composedItemsOf(evs, ids, win, reads.sat, blockerGapsOfStates(all), seatID)...)
		for _, b := range passBlockersOf(evs, ids, win, reads.sat, blockerGapsOfStates(all), freshMaterialOfStates(all), reads.found, reads.parts) {
			// AN UNREAD OR UNSOUND CHECK OF ITS IS ITS DEBT UNTIL ITS GAP IS MINTED; from then the item
			// stays on the list as not owed — blue's remedy clears it, or the lens's own check of the
			// sentence that holds, if it checks it again. A READING OF ITS THAT FINDS AGAINST IS ITS DEBT
			// while no gap of the class stands on the subject (readingDebtsOf): it blocks, and the
			// envelope gate refuses the sitting's envelope over it until the lens mints the gap or reads
			// again.
			if (b.Kind == BlockerFailedCheck || b.Kind == BlockerReadingDebt) && b.Owner == seatID {
				s.Open = append(s.Open, b.asItem(b.WorkItem(), b.owed()))
				continue
			}
			// AN UPHELD POSITION NAMING THIS LENS IS ITS AUDIT TO HAVE, in a sitting opened after the
			// ruling — one already open when the bench ruled cannot clear it, as an edited sentence's
			// cannot (positionheard.go). The PASS gate waits for that sitting to be sat through; the
			// lens's own list is discharged once the whole report has been delivered in it. A sitting
			// opened under an agent is sat through only at its close, which follows the envelope this
			// list gates, so an item blocking until then would hold every live sitting open for good.
			if b.Kind == BlockerUpheldPosition && b.Owner == seatID {
				if latest := win.LatestSittingOf(seatID); latest > b.since {
					if reads.delivered {
						s.Open = append(s.Open, b.asItem(upheldAuditDeliveredItem(b), false))
					} else {
						s.Open = append(s.Open, b.asItem(upheldAuditItem(b), true))
					}
				}
				continue
			}
			// A SETTLED INQUIRY NO CHECK STANDS ON IS ITS OWNER'S TO JUDGE, in a sitting opened after its
			// latest fate and its latest gap — a check from a sitting already open when either landed is
			// refused (requireInquiryCheck), so such a sitting does not list it; the next plan readies
			// the lens.
			if b.Kind == BlockerUncheckedInquiry {
				if b.Owner == seatID && win.LatestSittingOf(seatID) > max(b.since, b.gapMint) {
					s.Open = append(s.Open, b.asItem(b.WorkItem(), true))
				}
				continue
			}
			// A QUESTION PART NO CHECK STANDS ON IS ITS OWNER'S TO JUDGE, on the same terms: in a sitting
			// opened after its latest coverage and its latest gap (requireQuestionPartCheck).
			if b.Kind == BlockerUncheckedPart {
				if b.Owner == seatID && win.LatestSittingOf(seatID) > max(b.since, b.gapMint) {
					s.Open = append(s.Open, b.asItem(b.WorkItem(), true))
				}
				continue
			}
			if (b.Kind != BlockerUnchecked && b.Kind != BlockerClosingOwed) || b.Owner != seatID {
				continue
			}
			if b.Kind == BlockerUnchecked && b.since != 0 && win.LatestSittingOf(seatID) <= b.since {
				continue
			}
			// AN EVIDENCE ANCHOR NO CHECK CAN REACH is not its to clear either: `verify` and
			// `reproduce` refuse an anchor the report holds no sentence for (LiveSentence), and blue's
			// retire of the anchor or cut of its sentence, or a report that renders again, is what
			// moves it. Asked of every
			// unchecked anchor, a citation and a computation alike: the gate reads no kind.
			if b.Kind == BlockerUnchecked && reads.unverifiable != nil {
				if why := reads.unverifiable(b.Subject); why != "" {
					s.Open = append(s.Open, b.asItem(b.WorkItem()+" — "+why+", so no check of this sitting can clear it", false))
					continue
				}
			}
			s.Open = append(s.Open, b.asItem(b.WorkItem(), true))
		}
	case "bench":
		// THE BENCH'S DOCKET AND MOTIONS ARE THE GATE'S LIST, read through passBlockersOf: every standing
		// docketing, and every unruled motion whose gavel the schema gives the bench — the same set the
		// outcome refusal names (requireBenchMotionsRuled). A second walk here could disagree with that
		// refusal, which is the drift the one list exists to end (#1202).
		//
		// ONLY WHAT THIS SITTING IS CONVENED TO RULE BLOCKS (benchHeld): a blocking item refuses the
		// sitting's envelope (EnvelopeRefusal), and what another sitting is convened for — a docketing on
		// a gap this sitting was not convened on, a petition filed while it sat — is not this sitting's to
		// rule. It stays on the list, holding the outcome.
		held := benchHeld(evs, ids, win)
		// A REMAND PAST THE LIMIT IS REFUSED (requireRemandWithinLimit), and the docketing's item says so
		// before the bench rules, by the write's own predicate (remandPastLimit, WorkGapState.remandLimit).
		limited := map[string]int64{}
		for _, g := range gaps {
			if g.Open && g.remandLimit > 0 {
				limited[g.ID] = g.remandLimit
			}
		}
		for _, b := range passBlockersOf(evs, ids, win, reads.sat, blockerGapsOfStates(gaps), freshMaterialOfStates(gaps), reads.found, reads.parts) {
			var key, what string
			switch {
			case b.Kind == BlockerDocketed:
				key = b.Detail
				what = fmt.Sprintf("docketing %s puts gap %s before the bench (%s): %s", b.Detail, b.About, b.cause, b.basis)
				if at, ok := limited[b.About]; ok {
					what += fmt.Sprintf(" — a remand of %s is refused: you remanded it at event %d, and %s; rule it for a side", b.About, at, RemandLimitRule)
				}
			case b.Kind == BlockerUnruledMotion && b.Owner == benchSeat:
				key, what = b.Subject, "motion "+b.Subject+" ("+b.Detail+") is unruled"
			default:
				continue
			}
			if held[key] {
				s.Open = append(s.Open, b.asItem(what+" — the gavel is yours and this sitting is convened to rule it; the run cannot end in a verdict while it stands", true))
				continue
			}
			s.Open = append(s.Open, b.asItem(what+" — the gavel is yours; it waits for the sitting convened for it, and the run cannot end in a verdict while it stands", false))
		}
	}
	// THE AFFORDANCES GO ON THE SAME LIST, and they go on it LAST so the blocking items read
	// first. They carry Blocks:false, so they are visible without being owed.
	s.Open = append(s.Open, availableOf(evs, win, all, role, seatID, reads.blueOut)...)
	// A SITTING FOR THE CLOSINGS ALONE HOLDS ONLY THE CLOSINGS (L44′): every act but a closing is
	// refused there (requireClosingsOnlySitting), so an item only another act clears is not this
	// sitting's to clear. It stays on the list, saying so, and holds the PASS as the gate reads it.
	if reads.closingsOnly {
		for i, it := range s.Open {
			if it.Blocks && !it.AnotherSeatClears && it.Kind != ItemKind(BlockerClosingOwed) {
				s.Open[i].Blocks = false
				s.Open[i].What += " — " + closingsOnlyHolds
			}
		}
	}
	return s
}

// closeList ends the list once every reader has added its items: the sitting's own (sittingOf) and
// the report text owed into it (reportTextItems), which WorkOfSeat joins after. A list closed before
// the join said nothing was owed, and complete, beside the report text it owed (#1986).
//
// AN EMPTY LIST MUST SAY IT IS EMPTY. `complete: true, open: []` is the answer a seat with
// nothing to do gets, and it is indistinguishable from a command that failed to find anything —
// so the seat assumes the work is somewhere else and goes looking for it. Measured across two
// runs: 531 `show` calls, 331 of them a lens, against a work list that had already told several
// of them they were complete.
//
// The statement is an ITEM rather than a field because `open` is what a seat reads; a seat that
// checks one place and finds a sentence has been answered, where a seat that finds `[]` has not.
// It is non-blocking, because having nothing to do is not an obligation.
//
// IT IS SAID TO A SEAT WHOSE WORK ARRIVES AS ITEMS, AND TO NO OTHER. The frontier, a lane and
// the synthesizer — every blue seat but the responding one — are dispatched to write: the
// inquiries, a draft, the report. No plan names them and nothing they owe is ever an item, so an
// empty list is what theirs always is, and "ending your turn now is the correct act" tells such
// a seat to stop before it has started. universe-m21's synthesizer quoted "no other projection
// holds work for you" as its only evidence about the record, and proposed five approaches the
// record already held.
func (s *SittingJSON) closeList(role, seatID string) {
	if len(s.Open) == 0 && WorkArrivesAsItems(role, seatID) {
		s.Open = append(s.Open, Item{What: "nothing is owed and nothing is available: this list is complete, not empty — no other projection holds work for you, and ending your turn now is the correct act", Kind: ItemNothingOwed})
	}
	s.Complete = !s.Blocked()
}

// Owed is the blocking items this seat's own act clears, and Board the blocking items another
// seat must clear, each in list order. Together they are every blocking item, so a reader that
// counts a seat's debt counts Owed and states Board as what the board holds.
func (s SittingJSON) Owed() (owed, board []Item) {
	for _, it := range s.Open {
		switch {
		case !it.Blocks:
		case it.AnotherSeatClears:
			board = append(board, it)
		default:
			owed = append(owed, it)
		}
	}
	return owed, board
}

// HoldsPass reports whether this seat's blocking items hold a PASS rather than the end of its
// turn. The chair's do: its blocking items are the PASS gate's blockers and its verdict, and
// nothing else (the chair arm of sittingOf), so a chair sitting with a PASS out of view ends with
// them open. Every other seat's blocking items are owed in the sitting that lists them.
func (s SittingJSON) HoldsPass() bool { return s.Role == "chair" }

// Blocked reports whether anything open is stopping closure. It is the one place `complete` is
// derived from, so the field and the per-item flag cannot disagree.
func (s SittingJSON) Blocked() bool {
	for _, it := range s.Open {
		if it.Blocks {
			return true
		}
	}
	return false
}

// sittingOfBlueRespond is the sitting blue-respond's work list is read in: the latest of
// record.BlueSittings, read while the run is running. sat is false for every other seat, and for a
// blue-respond the record holds no dispatched sitting of. Once blue has registered for its dispatch,
// the gaps the list names as found closed (engagedOf) are read off it, so the list and the sitting
// name one set of gaps.
func sittingOfBlueRespond(evs []*Event, win WindowIndex, seatID string) (BlueSitting, bool) {
	if seatID != blueRespondSeat {
		return BlueSitting{}, false
	}
	ss := BlueSittings(evs, win, WhileRunning) // the work list is read while blue sits
	if len(ss) == 0 {
		return BlueSitting{}, false
	}
	return ss[len(ss)-1], true
}

// EngagedJSON is what the dispatch blue-respond is to sit for engaged it on — the work list's
// `engaged` (WorkJSON.Engaged).
type EngagedJSON struct {
	// GapIDs are the gaps the dispatch named, in its order.
	GapIDs []string `json:"gap_ids"`
	// FoundClosed is each of those a close landed on after the dispatch and before this sitting's
	// register — its lens sat first and closed it — or, where the sitting has not registered yet,
	// before this read. It is what the sitting's envelope names as found closed. Never omitted: an empty list
	// is "every engaged gap is open".
	FoundClosed []FoundClosedJSON `json:"found_closed"`
	// Owed is the gaps this sitting owes an `engage` on (engagementsOwedOnTheWorkList), before its
	// register as well as after: in the last epoch blue answers in, each open gap blue authors minted
	// after this sitting's dispatch that no dispatch row of this epoch engages blue on, in mint
	// order. It is exactly the set the act must name, and it is empty when none is owed and once the
	// act is recorded. Never omitted.
	Owed []string `json:"owed"`
}

// FoundClosedJSON is one engaged gap blue found closed: the seat whose close it was, and the fate
// that close gave it (the Disposition vocabulary, as `estopped` carries it).
type FoundClosedJSON struct {
	ID           string `json:"id"`
	ClosedBySeat string `json:"closed_by_seat"`
	Fate         string `json:"fate"`
}

// engagedOf is the engaged block of the dispatch blue-respond is to sit for, or nil where no
// dispatch names it.
//
// IT IS KEYED ON THE DISPATCH, NOT ON THE REGISTER. Blue reads its work list with its dispatch,
// before it registers, and a block read off its latest registered sitting names the dispatch
// before: universe-wave-b's blue was dispatched on one set of gaps and read another in `engaged` in
// four epochs running, and read the whole board to choose between them. So a dispatch the seat has
// not sat for (owedSitting — the reading the "you have not registered" item on this list comes
// from) is the block, split by the closes that have landed since its row (engagementOf); once the
// seat registers, the block is the sitting's own (sittingOfBlueRespond), which is that same split
// read up to the register.
func engagedOf(evs []*Event, win WindowIndex, gaps []WorkGapState, seatID string) *EngagedJSON {
	if seatID != blueRespondSeat {
		return nil
	}
	live := evs
	s, sat := sittingOfBlueRespond(live, win, seatID)
	if d, owed := owedSitting(live, win, seatID); owed {
		s, sat = engagementOf(live, d, int64(len(live))), true
	}
	if !sat {
		return nil
	}
	e := &EngagedJSON{GapIDs: strs(s.Engaged), FoundClosed: []FoundClosedJSON{}, Owed: []string{}}
	for _, o := range engagementsOwedOnTheWorkList(live, win, openOf(gaps)) {
		e.Owed = append(e.Owed, o.GapID)
	}
	for _, fc := range s.FoundClosed {
		e.FoundClosed = append(e.FoundClosed, FoundClosedJSON{ID: fc.GapID, ClosedBySeat: fc.Act.GetSeatId(), Fate: fc.Fate()})
	}
	return e
}

// thisSitting is the seat's own live events in its latest sitting: the acts the write path stored
// there. That sitting opened at the hook's bracket or at a
// register, and a register under the bracketed agent joined it — so a log filed between the
// bracket and that register is in the sitting, as the record says. A seat that has never sat has
// no earlier sitting to borrow from: its acts are in none, and that is its window.
func thisSitting(evs []*Event, win WindowIndex, seatID string) []*Event {
	latest := win.LatestSittingOf(seatID)
	var out []*Event
	for _, e := range evs {
		if e.GetSeatId() == seatID && win.Of(e).SittingID == latest {
			out = append(out, e)
		}
	}
	return out
}

// benchRegisteredSince reports whether the bench's current sitting opened after the dispatch row d and
// registered an occasion. d.at is a place in the stream's positions, as owedSitting reads it.
func benchRegisteredSince(evs []*Event, win WindowIndex, d dispatchRow) bool {
	seq := make([]int64, len(evs))
	for i := range seq {
		seq[i] = int64(i)
	}
	if placesOf(evs, seq, win)[win.LatestSittingOf(benchSeat)] <= d.at {
		return false
	}
	for _, e := range thisSitting(evs, win, benchSeat) {
		if r, ok := recordpb.BodyAs[*recordpb.Register](e); ok && r.Occasion != nil {
			return true
		}
	}
	return false
}

// movedThisSitting is the gaps the seat filed a motion on in its current sitting (a docket motion
// names its gap).
func movedThisSitting(evs []*Event, win WindowIndex, seatID string) map[string]bool {
	moved := map[string]bool{}
	for _, e := range thisSitting(evs, win, seatID) {
		if m, ok := recordpb.BodyAs[*recordpb.Motion](e); ok {
			if g := m.GetDocket().GetGapId(); g != "" {
				moved[g] = true
			}
		}
	}
	return moved
}

// logsThisSitting splits the sitting's log entries by who wrote them: the seat's own, and the
// refusals and failed calls the TOOL recorded against it. They answer different questions — whether the seat has
// spoken, and whether it met friction the tool could see — so neither may stand in for the other.
func logsThisSitting(evs []*Event, win WindowIndex, seatID string) (seatEntries, toolRefusals int) {
	for _, e := range thisSitting(evs, win, seatID) {
		l, ok := recordpb.BodyAs[*recordpb.Log](e)
		if !ok {
			continue
		}
		switch {
		case l.GetSource() == recordpb.LogSource_LOG_SOURCE_TOOL &&
			(l.GetType() == recordpb.LogType_LOG_TYPE_REFUSAL || l.GetType() == recordpb.LogType_LOG_TYPE_FAILURE):
			toolRefusals++
		case l.GetSource() != recordpb.LogSource_LOG_SOURCE_TOOL:
			seatEntries++
		}
	}
	return seatEntries, toolRefusals
}

// The gap rows carry awaiting_evidence off the view, the column the close gate reads, so the sitting
// and the gate cannot disagree about what is owed.

// sittingRecordedNothing reports whether the seat's current sitting holds no ACTS — nothing of a type
// recordsql.NotActs does not list, the definition seat_metrics counts acts by.
//
// It reads the one window every per-sitting reader does (thisSitting), so "this sitting" means one thing
// on this surface: the seat's acts the write path stored in its latest sitting — opened by its
// register, or by the hook's sitting_open where the configuration names one seat.
func sittingRecordedNothing(evs []*Event, win WindowIndex, seatID string) bool {
	if win.LatestSittingOf(seatID) == 0 {
		// No sitting has opened for this seat at all, so there is no empty sitting to excuse —
		// and saying "nothing recorded" here would discharge a duty the seat has not reached.
		return false
	}
	for _, e := range thisSitting(evs, win, seatID) {
		if !slices.Contains(recordsql.NotActs, e.GetType()) {
			return false
		}
	}
	return true
}

// openOf answers whether a gap is open, off the work list's gap rows: an id the rows do not hold is
// not open.
func openOf(gaps []WorkGapState) func(string) bool {
	open := map[string]bool{}
	for _, g := range gaps {
		open[g.ID] = g.Open
	}
	return func(id string) bool { return open[id] }
}
