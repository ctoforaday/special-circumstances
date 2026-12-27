package seatclass

import (
	"slices"
	"testing"
)

// ONE ANSWER TO "WHAT ROLE IS THIS SEAT", and it is the roster's. An id the roster does not carry
// and no lane count generates has no role: a spelling that starts like a seat's is not that seat.
func TestTheRoleOfASeatIsItsRosterRow(t *testing.T) {
	for id, want := range map[string]string{
		"red-chair": "chair", "blue-respond": "blue", "blue-synthesize": "blue", "frontier": "blue",
		"judge": "bench", "operator": "operator",
		"red-lens-adversary": "lens", "red-lens-architecture": "lens", "red-lens-computation": "lens",
		"red-lens-dark-side": "lens", "red-lens-evidence": "lens", "red-lens-logic": "lens", "red-lens-voice": "lens",
		"blue-lane-1": "lane", "blue-lane-2": "lane", "blue-lane-3": "lane", "blue-lane-12": "lane",
		"blue-x": "", "judge-x": "", "judgement": "", "red-chair-x": "", "red-lens-banana": "",
		"frontierx": "", "operatorX": "", "harness": "", "": "", " ": "",
		"blue-lane-0": "", "blue-lane-01": "", "blue-lane-": "", "blue-lane-+1": "", "blue-lane--1": "", "blue-lane-1x": "",
	} {
		if got := RoleOfSeat(id); got != want {
			t.Errorf("RoleOfSeat(%q) = %q, want %q", id, got, want)
		}
	}
	for id, s := range Seats {
		if got := RoleOfSeat(id); got != s.Role {
			t.Errorf("RoleOfSeat(%q) = %q, and its roster row says %q", id, got, s.Role)
		}
	}
}

// THE BASE OF A SEAT IS ITS ROSTER ROW'S, a lane's is Lane's, and an id that is no seat has none:
// every base but the operator's empty one keys a tier class.
func TestTheBaseOfASeatIsItsRosterRows(t *testing.T) {
	for id, want := range map[string]string{
		"frontier": "frontier", "judge": "judge", "red-chair": "red-chair", "blue-respond": "blue-respond",
		"blue-synthesize": "blue-synthesize", "red-lens-voice": "red-lens", "red-lens-dark-side": "red-lens",
		"blue-lane-1": "blue-lane", "blue-lane-12": "blue-lane",
		"operator": "", "red-lens-banana": "", "blue-lane-0": "", "blue-lane": "", "other": "", "": "",
	} {
		if got := BaseOfSeat(id); got != want {
			t.Errorf("BaseOfSeat(%q) = %q, want %q", id, got, want)
		}
	}
	for id, s := range Seats {
		if got := BaseOfSeat(id); got != s.Base {
			t.Errorf("BaseOfSeat(%q) = %q, and its roster row says %q", id, got, s.Base)
		}
		if s.Base != "" && ClassOf(s.Base) == "" {
			t.Errorf("%s's base %q keys no tier class", id, s.Base)
		}
	}
}

// A role's seats are the rows that carry it; the roles are the ones some row carries.
func TestTheSeatsOfARoleAreItsRosterRows(t *testing.T) {
	if got := SeatsOfRole("bench"); !slices.Equal(got, []string{"judge"}) {
		t.Errorf("SeatsOfRole(bench) = %v, want [judge]", got)
	}
	if got := SeatsOfRole("blue"); !slices.Equal(got, []string{"blue-respond", "blue-synthesize", "frontier"}) {
		t.Errorf("SeatsOfRole(blue) = %v", got)
	}
	if got := SeatsOfRole("nobody"); len(got) != 0 {
		t.Errorf("SeatsOfRole(nobody) = %v, want none", got)
	}
	if got := Roles(); !slices.Equal(got, []string{"bench", "blue", "chair", "lane", "lens", "operator"}) {
		t.Errorf("Roles() = %v", got)
	}
}
