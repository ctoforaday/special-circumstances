package fuzz

import (
	"strings"
	"testing"
)

// THE CLASS A LENS'S READINGS OF A CITATION DO NOT ADMIT IS ASKED OF THE RECORD: a reading that reads
// nothing replaces none, so after the lens's `refutes` its `unreachable` admits claim_contradicts_source
// still, and the class refused for want of a reading is the misattribution. Each row's class is minted
// through the built binary and refused naming the latest reading.
func TestTheDriveRefusesTheClassTheReadingsDoNotAdmit(t *testing.T) {
	const blue, lens = "blue-respond", "red-lens-evidence"
	for _, c := range []struct{ first, later, class, want string }{
		{"refutes", "unreachable", "", classMisattribution},
		{"absent", "unreachable", "", classContradicts},
		{"supports", "unreachable", "", classContradicts},
		{"supports", "refutes", classContradicts, classMisattribution},
		{"refutes", "absent", classMisattribution, classContradicts},
		{"refutes", "supports", "", classContradicts},
	} {
		t.Run(c.first+" then "+c.later, func(t *testing.T) {
			r := stagedRunner(t)
			if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
				t.Fatalf("record the lanes' parts: %v", err)
			}
			r.sit("blue", blue)
			id := r.citeAs(t, blue, "§ fuzz sentence", "/class-not-admitted")
			other := r.citeAs(t, blue, "The cost is rising over time", "/class-not-admitted-other")
			for _, as := range []string{c.first, c.later} {
				r.sit("lens", lens)
				r.do("verify", lens).set("--anchor", id).set("--as", as).set("--confidence", "high").set("--reason", "fuzz: what the source says").admit()
			}
			// ANOTHER CITATION'S READING AND ANOTHER LENS'S SAY NOTHING OF THIS ONE'S.
			r.do("verify", lens).set("--anchor", other).set("--as", "refutes").set("--confidence", "high").set("--reason", "fuzz: what the source says").admit()
			r.sit("lens", "red-lens-logic")
			r.do("verify", "red-lens-logic").set("--anchor", id).set("--as", "refutes").set("--confidence", "high").set("--reason", "fuzz: what the source says").admit()
			got := r.classNotAdmitted(lens, id, c.class)
			if got != c.want {
				t.Fatalf("classNotAdmitted = %q, want %q", got, c.want)
			}
			r.readingMintRefused(lens, got, aboutArgs(id), "is `"+c.later+"`")
			if r.actErr != "" {
				t.Errorf("the drive's refused mint answered otherwise: %s", strings.TrimSpace(r.actErr))
			}
		})
	}
	if r := stagedRunner(t); r.classNotAdmitted(lens, "C-00000000", classContradicts) != classMisattribution {
		t.Error("a reading that admits the contradiction leaves the misattribution unadmitted")
	}
}

// THE (refutes, not the work) PAIR ADMITS BOTH CLASSES, so the drive mints neither to be refused.
func TestNoClassIsRefusedWhereTheReadingsAdmitBoth(t *testing.T) {
	const blue, lens = "blue-respond", "red-lens-evidence"
	r := stagedRunner(t)
	if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
		t.Fatalf("record the lanes' parts: %v", err)
	}
	r.sit("blue", blue)
	id := r.citeAs(t, blue, "§ fuzz sentence", "/class-not-admitted")
	r.sit("lens", lens)
	r.do("verify", lens).set("--anchor", id).set("--as", "refutes").set("--confidence", "high").set("--reason", "fuzz: what the source says").admit()
	if got := r.classNotAdmitted(lens, id, classMisattribution); got != "" {
		t.Errorf("classNotAdmitted = %q where the standing refutes admits the one class and the copy not the work the other, want none", got)
	}
}
