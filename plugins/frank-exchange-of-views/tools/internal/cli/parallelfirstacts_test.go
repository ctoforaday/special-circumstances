package cli

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatenv"
)

// together runs n calls at once, each held as its first write is about to open its transaction until
// every one of them is there or has returned: all n have then read a record with no register of this
// agent on it, which is the race a seat's parallel first calls run.
func together(t *testing.T, n int, call func(i int) error) []error {
	t.Helper()
	var mu sync.Mutex
	at, all := 0, make(chan struct{})
	arrive := func() {
		mu.Lock()
		defer mu.Unlock()
		if at++; at == n {
			close(all)
		}
	}
	was := record.WriteBegins
	defer func() { record.WriteBegins = was }()
	record.WriteBegins = func() {
		select {
		case <-all:
			return
		default:
		}
		arrive()
		<-all
	}
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = call(i)
			select {
			case <-all:
			default:
				arrive() // it returned without a write; nobody waits for it
			}
		}()
	}
	wg.Wait()
	return errs
}

// registersOf is how many registers the record holds for agent.
func registersOf(t *testing.T, runDir, agent string) int {
	t.Helper()
	n := 0
	for _, e := range events(t, runDir) {
		if r, ok := recordpb.BodyAs[*recordpb.Register](e); ok && r.GetAgentId() == agent {
			n++
		}
	}
	return n
}

// A SEAT'S PARALLEL FIRST ACTS ALL LAND, UNDER ONE REGISTER. universe-p247's evidence lens sent six
// `verify` calls in one batch as its first acts: each read that the agent had no register, one
// registered it, and the other five were refused as a repeated register none of them had run.
func TestASeatsParallelFirstActsAllLandUnderOneRegister(t *testing.T) {
	runDir := seatRun(t)
	const agent, acts = "agent_six_first_acts", 6
	t.Setenv(seatenv.AgentVar, agent)
	errs := together(t, acts, func(i int) error {
		root := NewRootFor(lensSeat)
		root.SetOut(&bytes.Buffer{})
		root.SetErr(&bytes.Buffer{})
		_, err := Invoke(root, []string{"log", "--run", runDir, "--seat-id", lensSeat, "--type", "defect", "--reason", fmt.Sprintf("parallel act %d", i)}, lensSeat)
		return err
	})
	for i, err := range errs {
		if err != nil {
			t.Errorf("parallel first act %d was refused: %v", i, err)
		}
	}
	landed := 0
	for _, e := range events(t, runDir) {
		if l, ok := recordpb.BodyAs[*recordpb.Log](e); ok && strings.HasPrefix(l.GetText(), "parallel act ") {
			landed++
		}
	}
	if landed != acts {
		t.Errorf("%d of %d parallel first acts landed", landed, acts)
	}
	if n := registersOf(t, runDir, agent); n != 1 {
		t.Errorf("the parallel first acts recorded %d registers, want one", n)
	}
	// THE STANDING RULE IS UNTOUCHED: the seat's own register after them is a repeat, and is refused.
	if _, err := run(t, "register", "--run", runDir, "--seat-id", lensSeat); err == nil || !strings.Contains(err.Error(), "already registered in this sitting") {
		t.Errorf("an explicit register after the acts = %v, want it refused as a repeat", err)
	}
}

// NO VERB THAT REGISTERS ITS SEAT IS REFUSED FOR A SIBLING HAVING DONE SO, every recording verb of
// every surface walked. Each is called bare, so most are refused for a missing flag — after the
// register, which is the only step under test. The bench's surface is not walked: its register states
// an occasion, so no act makes it.
func TestNoVerbIsRefusedBecauseAParallelFirstActRegisteredItsSeat(t *testing.T) {
	runDir := seatRun(t)
	roles := make([]string, 0, len(AllRoots()))
	for role := range AllRoots() {
		roles = append(roles, role)
	}
	sort.Strings(roles)
	raced := map[string]bool{}
	for _, role := range roles {
		surface := seat.DispatchedAs(AllRoots()[role])
		if record.SeatOwesOccasion(surface) {
			continue
		}
		for _, path := range runnableCommands(t, surface, runDir) {
			leaf, _, err := NewRootFor(surface).Find(path)
			if err != nil {
				t.Fatal(err)
			}
			if seat.RecordType(leaf) == "" || leaf.Name() == "register" {
				continue
			}
			name := role + "/" + strings.Join(path, " ")
			agent := "agent_racing_" + strings.ReplaceAll(name, " ", "_")
			t.Setenv(seatenv.AgentVar, agent)
			errs := together(t, 3, func(int) error {
				_, err := callLeaf(t, surface, path, runDir)
				return err
			})
			t.Setenv(seatenv.AgentVar, "")
			for _, err := range errs {
				if err != nil && strings.Contains(err.Error(), "already registered") {
					t.Errorf("%s was refused because a parallel first act had registered its seat: %v", name, err)
				}
			}
			switch n := registersOf(t, runDir, agent); n {
			case 0: // refused before the register: nothing raced
			case 1:
				raced[name] = true
			default:
				t.Errorf("%s: three parallel first acts recorded %d registers", name, n)
			}
		}
	}
	// A walk that stops reaching the register measures nothing and reports green.
	if len(raced) < 20 {
		t.Fatalf("raced %d verb(s) through the register — the walk is not reaching them: %v", len(raced), raced)
	}
	t.Logf("raced %d verbs", len(raced))
}
