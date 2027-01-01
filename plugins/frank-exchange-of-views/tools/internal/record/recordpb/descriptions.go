package recordpb

import (
	"fmt"
	"strings"
	"sync"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/terms"
)

// WHAT EACH ENUM VALUE MEANS, DECLARED ONCE, ON THE VALUE.
//
// A set rendered as six bare words leaves a seat guessing which situation warrants which. The
// prose is not decoration: it is generated into the CLI's --help, into the refusal a seat reads
// when it gets one wrong, and into the record's vocabulary tables, so the help cannot drift from
// the check — both are built from the value's own annotation.
//
// A value carries its meaning one of two ways, and exactly one. `(means)` is the sentence itself,
// for a meaning that belongs to the enum. `(defined_term)` names an entry of the terms registry,
// for a meaning that is a concept the registry already defines: the glossary every seat is handed
// and the menu beside it then render one authored sentence, where two hand-kept glosses of one
// concept drift apart.

// THE EXEMPTION IS GONE, AND ITS PREMISE IS WHY.
//
// `undocumentedEnums` held EventType (and, until it was removed, SchemaVersion), on the reason "whose values no seat ever
// types, so no --help renders them". That was true, and it was scoped to the only consumer `means`
// had when it was written. There are three now: --help, the refusal a seat reads, and the record's
// own vocabulary TABLES — and the third has an audience the first two do not, a human reading the
// database directly. `events.type` is the column every join keys on. Leaving it undocumented meant
// the one word that says WHAT AN ACT WAS could not be joined to what it means, in the artifact that
// exists to be read after the run.
//
// The exemption also cost the schema a wall: with no vocabulary table there was nothing for
// `events.type` to reference, so it was bare TEXT — the only such column left once the arms were
// repaired.

// DeclineClause is the two reasons an inquiry is declined and the limit on both, stated once: the
// `(means)` of `declined` renders it through `{{.DeclineClause}}`, and every work item, refusal and help
// page that says which fate settles an inquiry prints it (record.DeclineRule).
const DeclineClause = "the question the run was asked does not need it, or another inquiry now asks it — the reason states which, naming that other inquiry by what it asks. An inquiry the question needs is never declined unless another, not itself declined, asks it; where one does, it may be declined whatever came of it"

// DemandClause is the live-answer demand on a gap's close, stated once: every refusal and help line
// that says when a `source` or `computation` gap closes renders this constant, and the two check
// kinds' `(means)` render it through `{{.DemandClause}}`. It lives here because the `(means)` that
// render it are read here, and recordpb imports no record package, while record and the command
// packages import recordpb.
const DemandClause = "a gap whose check kind is `source` or `computation` owes a live answer while its subject stands in the report — the anchor it is about, or the claim its marker marks, which leaves the report only with that marker. While its subject stands, the gap closes, under every disposition, only on a live answer (a live citation or computation of that kind placed as its answer), or once the seat whose check it carries checks the anchor it is about again after the gap was minted and the check holds (under `source` a reading that backs the sentence, under `computation` a `sound` judgement); once its subject has left the report, nothing more is owed. A demand its lens no longer holds goes before the bench, whose closing ruling is not held to it"

// EnumValueDoc returns the prose for one enum value: its `(means)`, or the terms registry's
// definition of the entry its `(defined_term)` names.
//
// The miss is LOUD, every way it can miss. A silent "" would render an empty --help line, which
// reads as a value with no meaning rather than a value whose meaning nobody wrote. A value that
// carries both annotations has two authors for one sentence; one that names a term the registry
// does not hold has none.
func EnumValueDoc(v protoreflect.EnumValueDescriptor) (string, error) {
	if v == nil {
		return "", noValue("the value's meaning")
	}
	a, err := annotationsOf(v)
	if err != nil {
		return "", err
	}
	means, term := a.Means, a.DefinedTerm
	switch {
	case means != "" && term != "":
		return "", fmt.Errorf("enum value %s carries both (means) and (defined_term) = %q — "+
			"one meaning has one author: keep (defined_term) and edit the registry's definition, or "+
			"keep (means)", v.FullName(), term)
	case means != "":
		return means, nil
	case term != "":
		return definedTerm(v, term)
	}
	return "", fmt.Errorf("no meaning on enum value %s — put one on the value itself, "+
		"`%s = N [(means) = \"…\"]`, or name the terms-registry entry that defines it, "+
		"`[(defined_term) = \"…\"]`; a set rendered as bare words leaves a seat guessing which "+
		"situation warrants which", v.FullName(), v.Name())
}

// definedTerm resolves a `(defined_term)` to the registry's definition of it, from the registry's
// generated table: the parsed registry, with its ban patterns compiled, is the vocabulary gate's.
func definedTerm(v protoreflect.EnumValueDescriptor, term string) (string, error) {
	if def, ok := terms.Defined(term); ok {
		return def, nil
	}
	return "", fmt.Errorf("enum value %s names the defined term %q, which the terms registry "+
		"(internal/terms/terms.json) does not define — name an entry's `term`, or give the value a (means)",
		v.FullName(), term)
}

// Spelling is the word a seat types: the enum value's name with its type prefix removed and
// lowercased, so CLOSURE_CLASS_DEFECT_ACCEPTED reads as `defect_accepted`.
func Spelling(v protoreflect.EnumValueDescriptor) string {
	prefix := wordsOf(v.Parent().(protoreflect.EnumDescriptor)).prefix
	return strings.ToLower(strings.TrimPrefix(string(v.Name()), prefix))
}

// BySpelling resolves a seat's word back to its value, exactly and case-sensitively: the gates
// downstream compare literally, so anything looser here re-opens the hole one layer down.
func BySpelling(e protoreflect.EnumDescriptor, word string) (protoreflect.EnumValueDescriptor, bool) {
	v, ok := wordsOf(e).byWord[word]
	return v, ok
}

// enumWords is one enum's spellings, built once per descriptor: every argument a seat types is
// resolved through BySpelling, and a scan that rebuilds the prefix for every value on every call is
// a measurable share of a short-lived process's CPU.
type enumWords struct {
	prefix string
	byWord map[string]protoreflect.EnumValueDescriptor
}

// enumWordsOf is keyed by the descriptor itself, not its full name, so a descriptor built at run
// time under a name the generated code also uses never reads the other one's words.
var enumWordsOf sync.Map // protoreflect.EnumDescriptor → *enumWords

func wordsOf(e protoreflect.EnumDescriptor) *enumWords {
	if w, ok := enumWordsOf.Load(e); ok {
		return w.(*enumWords)
	}
	prefix := enumPrefix(e)
	w := &enumWords{prefix: prefix, byWord: map[string]protoreflect.EnumValueDescriptor{}}
	for i := 0; i < e.Values().Len(); i++ {
		v := e.Values().Get(i)
		if isZeroValue(v) {
			continue
		}
		word := strings.ToLower(strings.TrimPrefix(string(v.Name()), prefix))
		// THE FIRST VALUE IN DECLARATION ORDER keeps a word, so an alias never answers for the value
		// declared before it.
		if _, taken := w.byWord[word]; !taken {
			w.byWord[word] = v
		}
	}
	actual, _ := enumWordsOf.LoadOrStore(e, w)
	return actual.(*enumWords)
}

// SameWord reports whether two spellings differ only in case or separators — the typo class, and
// nothing wider. `defect-accepted` and `Defect_Accepted` are the same word;
// `accepted` and `defect_accepted` are not. Two readers: the enum refusal names a near miss
// with it (record/enumvalue.go), and migrate resolves an era's respelling with it
// (migrate/registry.go). A near miss nobody names is a refusal that hides that the word was right.
func SameWord(a, b string) bool {
	strip := func(s string) string {
		return strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(s))
	}
	return strip(a) == strip(b)
}

// enumPrefix derives the SCREAMING_SNAKE prefix protoc-gen-go gives an enum's values.
func enumPrefix(e protoreflect.EnumDescriptor) string {
	var b strings.Builder
	name := string(e.Name())
	for i, r := range name {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return strings.ToUpper(b.String()) + "_"
}

// isZeroValue reports whether this is the enum's UNSPECIFIED zero, which names no seat-facing
// choice. Grade's zero is the exception that proves the rule — it is the `undefined` sentinel and
// is still never something a seat TYPES.
func isZeroValue(v protoreflect.EnumValueDescriptor) bool { return v.Number() == 0 }

// RulerOf returns the seat role that holds the gavel for a motion subject.
//
// ONE DECLARATION, TWO READERS. `internal/cli/motion` adds `rule` only to this role's command
// tree. The PASS gate, in `internal/record`, cannot import the CLI, so its refusal names the role
// from here: a seat blocked behind an unruled petition is told the bench rules it, not told to
// rule a motion whose gavel it does not hold and cannot obtain.
//
// The miss is LOUD for the same reason EnumValueDoc's is: a silent "" would put a role-shaped
// hole in a refusal message, which reads as a motion nobody has to rule.
func RulerOf(v protoreflect.EnumValueDescriptor) (string, error) {
	if v == nil {
		return "", noValue("the ruler")
	}
	a, err := annotationsOf(v)
	if err != nil {
		return "", err
	}
	if a.RuledBy != "" {
		return a.RuledBy, nil
	}
	return "", fmt.Errorf("no ruler on motion subject %s — put one on the value itself, "+
		"`%s = N [(ruled_by) = \"…\"]`; a subject nobody holds the gavel for is a motion that "+
		"blocks a PASS and can never be answered", v.FullName(), v.Name())
}

// SubjectRuler is RulerOf keyed by the enum value a record carries.
func SubjectRuler(s MotionSubject) (string, error) {
	vd, err := declaredValue(s)
	if err != nil {
		return "", err
	}
	return RulerOf(vd)
}

// SeatMayFile reports whether a SEAT may put this log type on the record, and whether the value
// answered the question at all.
//
// The undeclared case is returned rather than defaulted, for the reason `Facet` returns it: a
// default here is an answer given on behalf of whoever added the value without one, and this
// facet exists because exactly that happened — `estoppel` means "the tool refused a mint" and the
// seat verb accepted it anyway, stamping source=SEAT on a refusal that never occurred (#782).
//
// The schema build already refuses a facet declared on some of an enum's values and not others,
// so in practice `declared` is false only for a vocabulary that declares it nowhere.
func SeatMayFile(t LogType) (may bool, declared bool, err error) {
	vd, err := declaredValue(t)
	if err != nil {
		return false, false, err
	}
	return Facet(vd, "seat_may_file")
}
