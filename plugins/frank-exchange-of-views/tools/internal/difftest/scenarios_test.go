package difftest

import "time"

// A SCRIPT NAMES AN ID BY THE PLACEHOLDER ITS GOLDEN SHOWS. Ids are random, so `--id GAP001` is the
// first gap id the scenario's output printed, `MOTION002` the second motion id, and the harness
// puts the real id back before the command runs (nonceMapper.resolve). Numbering is by first
// APPEARANCE, per kind.
//
// noSuchGap is the gap id that names nothing: the shape of a gap id, which no mint produces in
// practice. It prints as written and takes no ordinal, and a placeholder no output has printed yet
// reaches the tool as the such id of its kind.
const noSuchGap = "G-00000000"

// The scenarios replay the oracle suite's behaviours as CLI command lists — the
// "29 oracle tests' scenarios exported as replayable command lists" the R2g plan
// calls for. Each names the oracle test it stands in for.

// hostile prose: the quoting recurrence class, plus the characters that expose
// Go's default HTML escaping (<, >, &) — a divergence that would otherwise show
// up only as a byte difference in ordinary seat prose.
const hostile = "quotes \" ' `backtick` $(subshell) ${var}\nnewline\ttab\nangle <brackets> & ampersand\nunicode — em-dash · ✓ 日本語\nbackslash \\ and \\n literal\n"

func scenarios() []scenario {
	base := func(verb string, args ...string) cmd { return cmd{verb: verb, args: args} }
	// exchange gives the open gaps their one counted exchange through the CLI alone: the chair's
	// dispatch engages blue on them, and blue sits and sits again having recorded nothing — a null
	// turn. A docket proposal on a gap waits for it. The chair's sitting must be open.
	exchange := []cmd{
		base("dispatch", "next", "--run", "{RUN}", "--seat-id", "red-chair"),
		base("register", "--run", "{RUN}", "--seat-id", "blue-respond"),
		base("register", "--run", "{RUN}", "--seat-id", "blue-respond"),
	}
	// convene is the dispatch readying the bench on a docketed gap once no party's closing is
	// awaited, and the bench's docket sitting that row convenes.
	convene := []cmd{
		base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
		base("dispatch", "next", "--run", "{RUN}", "--seat-id", "red-chair"),
		base("register", "--run", "{RUN}", "--seat-id", "judge", "--occasion", "docket"),
	}
	// windowEnds is the assignee sitting twice: a proposal's assignee window ends, unaccepted, and
	// the next dispatch dockets the proposal.
	windowEnds := []cmd{
		base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
		base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
	}
	// proposeClose is seat's proposal of gap's close as class, verified by the proposer.
	proposeClose := func(seatID, gap, class, reason string) cmd {
		return base("motion", "docket", "file", "close", "--run", "{RUN}", "--seat-id", seatID, "--id", gap, "--as", class,
			"--verified-by", seatID, "--verified-with", "the report read", "--verified-against", "report.md#S2", "--reason", reason)
	}
	seq := func(parts ...[]cmd) []cmd {
		var out []cmd
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}

	return []scenario{
		{
			name: "register_pointer_and_seq", // oracle: roundOf/register; per-shard monotonic seq
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "blue-respond"),
				base("position", "--run", "{RUN}", "--seat-id", "red-chair", "--reason", "first pass"),
				base("log", "--run", "{RUN}", "--seat-id", "blue-respond", "--reason", "no PDF extraction"),
				// implicit register: a seat that never registered still records
				base("mint", "--run", "{RUN}", "--seat-id", "red-lens-logic", "--key", "K1", "--class", "spec_underspecification", "--check-kind", "document", "--check", "x",
					"--severity", "medium", "--likelihood", "high", "--impact", "medium", "--quote", "A claim sits under S2.", "--problem", "unfounded leap"),
			},
		},
		{
			name: "mint_validation", // oracle: acceptance_check required; class required; unknown grade
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--problem", "no check given"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--check-kind", "document", "--check", "run it", "--problem", "no class given"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "run it",
					"--severity", "catastrophic", "--problem", "bad grade"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "grep the sites",
					"--severity", "high", "--likelihood", "high", "--impact", "medium", "--complexity", "low", "--problem", "a real one"),
			},
		},
		{
			name: "gap_class_enum", // a gap's class is a word of the closed GapClass set; the catch-all owes a reason
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "invented-class", "--check-kind", "document", "--check", "x", "--problem", "p",
					"--severity", "low", "--likelihood", "low", "--impact", "low"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "false-universal", "--check-kind", "document", "--check", "x", "--problem", "near miss",
					"--severity", "low", "--likelihood", "low", "--impact", "low"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "false_universal", "--check-kind", "document", "--check", "count the cases",
					"--severity", "low", "--likelihood", "low", "--impact", "low", "--problem", "an always class"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "structure_noncompliance", "--check-kind", "document", "--check", "read the order",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--problem", "a never class"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "apply the term",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", "a by_grade class"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "unclassified", "--check-kind", "document", "--check", "x",
					"--severity", "low", "--likelihood", "low", "--impact", "low", "--problem", "no class fits, no reason"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "unclassified", "--check-kind", "document", "--check", "read the gloss",
					"--severity", "low", "--likelihood", "low", "--impact", "low", "--problem", "no class fits",
					"--reason", "nearest is spec_underspecification, which covers a term left undefined; this term is defined twice"),
			},
		},
		{
			name: "close_validation_and_archive", // oracle: anchor OR carried-from; a close states its reason
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				// A close stands on the lens's delivery, so the lens reads it before the close rules answer.
				readStep("red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "partial_control_coverage", "--check-kind", "document", "--check", "refetch",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--complexity", "medium", "--problem", "source moved"),
				base("close", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001"),
				base("close", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", noSuchGap, "--as", "repaired", "--verified-by", "L1",
					"--verified-with", "git show", "--verified-against", "7bc501e:x", "--reason", "checked"),
				base("close", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--as", "repaired",
					"--verified-by", "L1", "--verified-with", "git show", "--verified-against", "7bc501e:x"),
				base("close", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--as", "repaired",
					"--verified-by", "L1", "--verified-with", "WebFetch", "--verified-against", "https://example.invalid/spec#s3",
					"--reason", "refetched; the source now resolves and supports the claim"),
			},
		},
		{
			name: "carried_from_renders_as_carried", // oracle: E0.5a inflation becomes unphraseable
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "reread",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", "carried case"),
				base("carry", "--run", "{RUN}", "--seat-id", "red-chair", "--id", "GAP001", "--carried-from", "1", "--as", "repaired"),
			},
		},
		{
			// oracle (T-B53): an amended gap's open row, closed row and risk cell carry [amended ×N],
			// and an unamended gap's none; each prints the current version of its wording.
			name: "an_amended_gap_is_marked_on_its_row",
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				readStep("red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "the first check",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", "the first wording, amended twice"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "unsourced_claim", "--check-kind", "document", "--check", "the second check",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", "the second wording, amended then closed"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "false_universal", "--check-kind", "document", "--check", "the third check",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", "the third wording, never amended"),
				base("amend", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--problem", "the first gap restated once", "--reason", "the defect is narrower"),
				base("amend", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP002", "--acceptance-check", "the second check, relaxed", "--reason", "the check asked too much"),
				base("close", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP002", "--as", "repaired", "--verified-by", "L1", "--verified-with", "Read",
					"--verified-against", "report.md#S2", "--reason", "the relaxed check is met"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("amend", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--problem", "the first gap restated twice", "--required-fix", "the fix, restated", "--reason", "narrower still"),
			},
		},
		{
			name: "multi_nonce_terminal_event_wins", // oracle: the 8/50 duplicate-dispatch anomaly
			cast: castOf("evidence"),                // the chair sits under a cast
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "a",
					"--severity", "low", "--likelihood", "low", "--impact", "low", "--problem", "from the stale dispatch"),
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"), // re-dispatch rotates the nonce
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "b",
					"--severity", "high", "--likelihood", "high", "--problem", "from the live dispatch",
					"--impact", "high"), // a second gap
			},
		},
		{
			name: "multi_nonce_mtime_fallback", // oracle: no terminal event -> latest mtime, explicitly
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("mint", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--key", "K1", "--class", "spec_underspecification", "--check-kind", "document", "--check", "x",
					"--severity", "low", "--likelihood", "low", "--impact", "low", "--quote", "A claim sits under S2.", "--problem", "older shard"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				{
					// `mint`, the verb itself: a role-prefixed spelling exits 2 with `no command named
					// "lens"`, and the golden would record that refusal as this scenario's second act.
					verb: "mint",
					args: []string{"--run", "{RUN}", "--seat-id", "red-lens-evidence", "--key", "K2", "--class", "false_universal", "--check-kind", "document", "--check", "x",
						"--severity", "low", "--likelihood", "low", "--impact", "low", "--quote", "A claim sits under S2.", "--problem", "newer shard"},
					mtimes: map[string]time.Time{
						"events-red-lens-evidence-NONCE001.jsonl": time.Unix(1_700_000_000, 0),
						"events-red-lens-evidence-NONCE002.jsonl": time.Unix(1_700_000_600, 0),
					},
				},
			},
		},
		{
			name: "regrade_history_is_recoverable", // oracle: E0.5b unauditability case
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "a",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--complexity", "high", "--problem", "graded high at mint"),
				base("regrade", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--severity", "medium"),
				base("regrade", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--severity", "medium",
					"--likelihood", "low", "--reason", "blue narrowed the scope; consequence shrank"),
				base("regrade", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--impact", "low",
					"--reason", "second movement, same id"),
			},
		},
		{
			// oracle: an act stands as filed, and a repeat the record refuses names the act that
			// answers the first — each followed here by that act, at the time its row states. The
			// named cases: a closure (a new gap on the defect where it stands: a closed gap stays
			// closed) and a position (the next sitting's).
			name: "a_repeated_act_names_its_answer",
			cast: castOf("evidence"), // the exchange a proposal waits on is the dispatch's, and a plan needs a cast
			cmds: seq([]cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				// The lens's closes stand on its delivery, so it reads it before the repeats are refused.
				readStep("red-lens-evidence"),
				base("register", "--run", "{RUN}", "--seat-id", "blue-respond"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "a",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--problem", "the first gap"),
				base("position", "--run", "{RUN}", "--seat-id", "red-chair", "--reason", "the board is  going in"),
				base("position", "--run", "{RUN}", "--seat-id", "red-chair", "--reason", "the board is clean going in"),
			}, exchange, []cmd{
				proposeClose("blue-respond", "GAP001", "not_a_defect", "the bench should decide the gap"),
				// A docketed gap's close is refused; a closure takes a gap nothing is before the bench on.
				base("close", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--as", "repaired", "--verified-by", "L1", "--verified-with", "Read",
					"--verified-against", "report.md#S2", "--reason", "verified at the leaf"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "a",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--problem", "the second gap"),
				base("close", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP002", "--as", "repaired", "--verified-by", "L1", "--verified-with", "Read",
					"--verified-against", "report.md#S2", "--reason", "verified at the  leaf"),
				base("close", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP002", "--as", "repaired", "--verified-by", "L1", "--verified-with", "Read",
					"--verified-against", "report.md#S2", "--reason", "verified at the leaf"),
				// The close's answer: a new gap on the defect where it still stands.
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "a",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--problem", "my closure lost a word: verified at the leaf"),
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("position", "--run", "{RUN}", "--seat-id", "red-chair", "--reason", "the board is clean going in"),
			}),
		},
		{
			name: "mint_idempotency_on_crash_retry", // oracle: --key returns the EXISTING id
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--key", "L5-F3", "--class", "spec_underspecification",
					"--check-kind", "document", "--check", "x", "--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", "minted once"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--key", "L5-F3", "--class", "spec_underspecification",
					"--check-kind", "document", "--check", "x", "--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", "minted once"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--key", "L6-F1", "--class", "spec_underspecification",
					"--check-kind", "document", "--check", "y", "--severity", "low", "--likelihood", "low", "--impact", "low", "--problem", "a different key mints"),
			},
		},
		{
			// oracle: the quoting recurrence class. The name is historical — the prose went through
			// --reason-file when this was written, and the golden is keyed on the name. It now goes
			// through --reason, the one prose spelling, as argv (no shell between harness and tool).
			name: "hostile_prose_via_file",
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("position", "--run", "{RUN}", "--seat-id", "red-chair", "--reason", hostile),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "x",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", hostile, "--reason", hostile),
				base("mint", "--run", "{RUN}", "--seat-id", "red-lens-logic", "--key", "K1", "--class", "spec_underspecification", "--check-kind", "document", "--check", "x",
					"--severity", "low", "--likelihood", "low", "--impact", "low", "--quote", "A claim sits under S2.", "--problem", "unfounded leap", "--reason", hostile),
			},
		},
		{
			name: "projections_debate_changelog_citations", // oracle: R2 projections
			cast: castOf("evidence"),                       // the exchange and the bench's sitting are the dispatch's
			cmds: seq([]cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("position", "--run", "{RUN}", "--seat-id", "red-chair", "--reason", "red's round position"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification", "--check-kind", "document", "--check", "x",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--problem", "docketed"),
				base("verify", "--run", "{RUN}", "--seat-id", "red-lens-evidence",
					"--title", "https://example.invalid/paper", "--trust", "high"),
			}, exchange, []cmd{
				// THE BENCH'S DISPOSITION IS TWO COMMANDS: blue proposes the act it wants on the
				// gap, the bench rules on that filing. The differential drives both because the
				// projection under test reads the JOIN — the gap is on the filing and the
				// disposition on the ruling.
				proposeClose("blue-respond", "GAP001", "not_a_defect", "the figure stands as stated, and the bench should say so"),
				// THE PARTIES ARGUE THE DOCKETED GAP before the bench rules: its assignee and blue.
				base("closing", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--reason", "the lens's closing", "--no-text"),
				base("closing", "--run", "{RUN}", "--seat-id", "blue-respond", "--id", "GAP001", "--reason", "blue's closing"),
			}, windowEnds, convene, []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("dispatch", "next", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "judge", "--occasion", "docket"),
				base("motion", "docket", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "DOCKETING001", "--remand",
					"--principle", "correctness over economy", "--tension", "thoroughness vs cost",
					"--review-flag", "the figure was never recomputed", "--settled", "the proposition this ruling bars", "--direction", "the figure recomputed from its source", "--reason", "the rationale body"),
				base("certify", "--run", "{RUN}", "--seat-id", "judge", "--reason", "what a human should re-examine"),
			}),
		},
		{
			name: "bench_petitions_and_halt", // oracle: W2c verbs, filed and ruled as motions
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("motion", "petition", "file", "--run", "{RUN}", "--seat-id", "red-chair", "--class", "safety",
					"--reason", "the design erodes a consent gate", "--relief", "halt and escalate"),
				base("register", "--run", "{RUN}", "--seat-id", "judge", "--occasion", "docket"),
				base("motion", "petition", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "MOTION001",
					"--as", "granted", "--relief", "Halt the run and escalate to a human before the next round.", "--binds", "both", "--reason", "the relief binds the coming seats"),
				base("halt", "--run", "{RUN}", "--seat-id", "judge", "--reason", "continuing would compromise the consent gate"),
			},
		},
		{
			name: "docket_ruling_requires_each_unconditional_field", // oracle: reasons, not just fates
			// A REAL GAP, A REAL FILING AND ITS DOCKETING FIRST, or the refusal measured is the
			// dangling reference rather than the missing field: the bench's ruling answers the
			// DOCKETING the dispatch writes for the filing.
			//
			// `--reason` is supplied on both attempts for the same reason: cobra refuses the
			// reason flag-group at PARSE, before the record sees the body at all, so an
			// invocation without it pins the parser's message and never reaches the contract this
			// scenario is named for. The four DocketRuling fields are refused at the RECORD write,
			// with the schema's reason (#1234): the first attempt omits --review-flag and
			// --settled, the second --tension, the third --principle, each pinning the refusal
			// for the first field it lacks; the fourth supplies all four, so the reopens-on/final
			// refusal answers. The fifth states --tension as "", which the write refuses as a
			// question skipped; the sixth remands with --final, which the write refuses because a
			// remand owes the direction its --direction states; and the seventh closes the gap with
			// a --direction, which the write refuses because a ruling that closes sends no exchange.
			cast: castOf("evidence"), // the exchange and the bench's sitting are the dispatch's
			cmds: seq([]cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "spec_underspecification",
					"--check-kind", "document", "--check", "x", "--severity", "medium",
					"--likelihood", "medium", "--impact", "medium", "--problem", "docketed"),
			}, exchange, []cmd{
				// Blue's proposed close is `repaired`: the rulings below side with blue, which applies it.
				proposeClose("blue-respond", "GAP001", "repaired", "repaired, and the bench should say so"),
				base("closing", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--id", "GAP001", "--reason", "the lens's closing", "--no-text"),
				base("closing", "--run", "{RUN}", "--seat-id", "blue-respond", "--id", "GAP001", "--reason", "blue's closing"),
			}, windowEnds, convene, []cmd{
				base("motion", "docket", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "DOCKETING001",
					"--for-author", "--reason", "r", "--principle", "p", "--tension", "t"),
				base("motion", "docket", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "DOCKETING001",
					"--for-author", "--reason", "r", "--principle", "p", "--review-flag", "none", "--settled", "s"),
				base("motion", "docket", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "DOCKETING001",
					"--for-author", "--reason", "r", "--tension", "t", "--review-flag", "none", "--settled", "s"),
				base("motion", "docket", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "DOCKETING001",
					"--for-author", "--reason", "r", "--principle", "p", "--tension", "t", "--review-flag", "none", "--settled", "s"),
				base("motion", "docket", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "DOCKETING001",
					"--for-author", "--reason", "r", "--principle", "p", "--tension", "", "--review-flag", "none", "--settled", "s", "--final"),
				base("motion", "docket", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "DOCKETING001",
					"--remand", "--reason", "r", "--principle", "p", "--tension", "t", "--review-flag", "none", "--settled", "s", "--final"),
				base("motion", "docket", "rule", "--run", "{RUN}", "--seat-id", "judge", "--id", "DOCKETING001",
					"--for-author", "--reason", "r", "--principle", "p", "--tension", "t", "--review-flag", "none", "--settled", "s", "--final",
					"--direction", "a reproduction on the shipped binary"),
			}),
		},
		{
			name: "role_boundaries_and_help_contracts", // oracle: the drift test
			cmds: []cmd{
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "risk_coverage_omission"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "blue-respond", "--class", "risk_coverage_omission"),
				base("close", "--run", "{RUN}", "--seat-id", "blue-respond", "--id", noSuchGap),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "judge", "--class", "risk_coverage_omission"),
				// Each seat's own tree, which is what a boundary IS now. These rows read
				// `lens help` … `bench help` and pinned four copies of the `--seat-id IS REQUIRED`
				// refusal: the role groups are gone, so no row here showed any seat's verbs.
				base("help", "--seat-id", "red-lens-evidence"),
				base("help", "--seat-id", "red-chair"),
				base("help", "--seat-id", "blue-respond"),
				base("help", "--seat-id", "judge"),
			},
		},
		{
			// THE SELF-EXEC PATH, through the built binary: every page below is this binary run again
			// with `<path> --help`. internal/cli's tests cannot reach it — their os.Executable() is the
			// test binary — so this golden is where the real path is pinned. The bench's surface and
			// blue's: the smallest seat tree, and the one the prompts send a seat to read first.
			// RENDERED FROM THE OPERATOR SURFACE, because `manual` is not on a seat's: the seat is
			// handed what it prints. --for names whose surface to walk, which is how agentgen writes
			// a seat's constitution, so this golden pins the path the generator actually takes.
			name: "manual_runs_every_help_page_live",
			cmds: []cmd{
				base("manual", "--seat-id", "operator", "--for", "judge"),
				base("manual", "--seat-id", "operator", "--for", "blue-respond"),
				// A LANE'S OWN, which carries no verb that changes the report once a part is on it.
				base("manual", "--seat-id", "operator", "--for", "blue-lane-1"),
				// AND THE OPERATOR'S OWN, which nothing pinned: the two rows above walk OTHER seats'
				// surfaces THROUGH this one, so every operator page — the diagnostics, the migration,
				// the dashboards — was help text no golden read. The rule that a surface change is
				// reviewed line by line has nothing to review for the surface the operator uses.
				base("manual", "--seat-id", "operator"),
			},
		},
		{
			name: "missing_required_flags", // oracle: --run and --seat-id are refused, not defaulted
			cmds: []cmd{
				base("mint", "--about-kind", "section", "--about", "Findings", "--seat-id", "red-lens-evidence"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}"),
				// An unknown verb on a real seat's tree. This was `merge not-a-verb`, which refused
				// the dead role word `merge` and never reached the verb it names.
				base("not-a-verb", "--run", "{RUN}", "--seat-id", "red-chair"),
			},
		},
		{
			name: "ids_stay_distinct_across_rounds", // a gap minted after the chair sits again is a third id, and the chair's spot-check and blue's motion name the earlier ones
			cast: castOf("evidence"),                // the exchange blue's proposal waits on is the dispatch's
			cmds: seq([]cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				// GAP001 is material: the dispatch engages blue only on a material gap, and blue's
				// proposal on it waits on that exchange.
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "doctrine_vs_implementation", "--check-kind", "document", "--check", "x",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--problem", "r1 first"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "doctrine_vs_implementation", "--check-kind", "document", "--check", "x",
					"--severity", "low", "--likelihood", "low", "--impact", "low", "--problem", "r1 second"),
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("mint", "--about-kind", "section", "--about", "Findings", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "doctrine_vs_implementation", "--check-kind", "document", "--check", "x",
					"--severity", "low", "--likelihood", "low", "--impact", "low", "--problem", "r2 first"),
				base("spot-check", "--run", "{RUN}", "--seat-id", "red-chair", "--ids", "GAP001, GAP002", "--reason", "both re-read"),
			}, exchange, []cmd{
				base("motion", "docket", "file", "regrade", "--run", "{RUN}", "--seat-id", "blue-respond", "--id", "GAP001",
					"--severity", "medium", "--reason", "the second failure is not required"),
			}),
		},
		{
			name: "full_round_integration",    // oracle: the integration test
			cast: castOf("evidence", "logic"), // the verdict folds the plan, and a plan needs a cast
			cmds: []cmd{
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-evidence"),
				base("verify", "--run", "{RUN}", "--seat-id", "red-lens-evidence",
					"--title", "https://example.invalid/a", "--trust", "high"),
				base("register", "--run", "{RUN}", "--seat-id", "red-lens-logic"),
				base("mint", "--run", "{RUN}", "--seat-id", "red-lens-logic", "--class", "spec_underspecification", "--check-kind", "document", "--check", "trace the inference",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--quote", "A claim sits under S4.", "--problem", "a leap of faith"),
				base("register", "--run", "{RUN}", "--seat-id", "red-chair"),
				base("mint", "--run", "{RUN}", "--seat-id", "red-lens-evidence", "--class", "partial_control_coverage", "--check-kind", "document", "--check", "refetch and diff",
					"--severity", "high", "--likelihood", "high", "--impact", "high", "--complexity", "medium",
					"--quote", "A claim sits under S2.", "--problem", "the cited source does not say this"),
				base("position", "--run", "{RUN}", "--seat-id", "red-chair", "--reason", "round one: the cited source does not say this"),
			},
		},
	}
}
