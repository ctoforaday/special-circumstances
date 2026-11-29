package recordsql_test

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/planguard"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// A SITTING TRIGGER'S STATEMENTS ARE HELD TO THE QUERY-PLAN GUARD'S OWN RULE. The guard plans the
// statements the code issues and every view on its own; a trigger's statements run inside the insert
// that fires it, whose plan lists none of them. So each is planned here, with a literal where it reads
// NEW, and judged as the guard judges a statement the code issues:
//
//   - no shape the guard reports (planguard.Analyzer.Shapes): a walk of a growing table under a
//     constraint or beneath a correlated subquery, an automatic index, a sort per outer row, a subplan
//     computed twice. A trigger's statement has no baseline to hold one;
//   - its whole plan is the golden's (testdata/sitting_trigger_plans.golden), as plans.golden holds
//     every issued statement's. The guard reports no search of a table's rowid range, which reads the
//     rows the range holds, so the golden is where one is read: the whole-delivery rule's upheld
//     position is such a search, over the position rulings before the report read.
//
// Regenerate with UPDATE_GOLDENS=1 go test ./internal/record/recordsql and read the diff.
func TestASittingTriggersStatementsAreHeldToThePlanGuard(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	t.Cleanup(func() { _ = recordsql.CloseUnder(dir) })
	db, err := recordsql.Open(filepath.Join(dir, "record.db"))
	if err != nil {
		t.Fatal(err)
	}
	views, err := planguard.Views(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	guard, err := planguard.NewAnalyzer(views)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT "name", "sql" FROM sqlite_master WHERE "type" = 'trigger'
	    AND ("name" LIKE 'sitting\_state\_%' ESCAPE '\' OR "name" = 'seat_delivery_report_read')`)
	if err != nil {
		t.Fatal(err)
	}
	bodies := map[string]string{}
	var names []string
	for rows.Next() {
		var name, ddl string
		if err := rows.Scan(&name, &ddl); err != nil {
			t.Fatal(err)
		}
		bodies[name] = ddl[strings.Index(ddl, "BEGIN")+len("BEGIN") : strings.LastIndex(ddl, "END")]
		names = append(names, name)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	var got strings.Builder
	planned := 0
	for _, name := range names {
		body := strings.NewReplacer(`NEW."event_id"`, `7`, `NEW."agent_id"`, `'a'`).Replace(bodies[name])
		if strings.Contains(body, "NEW.") {
			t.Fatalf("%s reads a column of NEW this test gives no literal for:\n%s", name, body)
		}
		for _, stmt := range strings.Split(body, ";") {
			stmt = strings.TrimSpace(stmt)
			if stmt == "" {
				continue
			}
			plan, err := planguard.PlanQuery(ctx, db, stmt)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if len(plan.Roots) == 0 {
				t.Errorf("%s: a statement with no plan row searches nothing, and the check reads nothing:\n%s", name, stmt)
			}
			for _, shape := range guard.Shapes(stmt, plan) {
				t.Errorf("%s: %s\n%s\n%s", name, shape, stmt, plan.Render())
			}
			got.WriteString("== " + name + "\n-- " + strings.Join(strings.Fields(stmt), " ") + "\n" + plan.Render() + "\n")
			planned++
		}
	}
	if len(names) != 5 || planned != 7 {
		t.Errorf("planned %d statement(s) of %d trigger(s); the five triggers hold seven", planned, len(names))
	}

	path := filepath.Join("testdata", "sitting_trigger_plans.golden")
	if os.Getenv("UPDATE_GOLDENS") == "1" {
		if err := os.WriteFile(path, []byte(got.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Log("golden rewritten — read the diff before committing it")
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no golden of the trigger statements' plans: %v\n\nGenerate it with UPDATE_GOLDENS=1 and read what it produced", err)
	}
	if string(want) != got.String() {
		t.Errorf("a sitting trigger's statement is planned otherwise than %s says.\n\nRegenerate with UPDATE_GOLDENS=1 go test ./internal/record/recordsql and read the diff:\n%s", path, got.String())
	}
}
