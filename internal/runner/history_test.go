package runner_test

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/runner"
)

type historyRow struct {
	ID                    string
	StartedAt, FinishedAt int64
	Status, Error, Logs   string
	ItemCount             sql.NullInt64
}

func history(t *testing.T, r *runner.Runner, scriptID string) []historyRow {
	t.Helper()
	rows, err := r.DB.Read.QueryContext(t.Context(), `SELECT id, started_at, finished_at, status, error, logs, item_count
		FROM runs WHERE script_id = ? ORDER BY started_at DESC, id DESC`, scriptID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()

	var runs []historyRow
	for rows.Next() {
		var row historyRow
		if err := rows.Scan(&row.ID, &row.StartedAt, &row.FinishedAt, &row.Status, &row.Error, &row.Logs, &row.ItemCount); err != nil {
			t.Fatal(err)
		}

		runs = append(runs, row)
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	return runs
}

func TestRunsAreRecordedInHistory(t *testing.T) {
	r, fake, claim := fixture(t)
	claim.StartedAt = fake.Now().UnixMilli()
	claim.Code = `ctx.log("one item")
		return {title="t", link="", description="", items={{guid="g", title="", link="", description="", pubDate=0}}}`
	fake.Advance(2 * time.Second)
	run(t, r, claim)

	failed := claim
	failed.RunID, failed.StartedAt = r.NewID(), fake.Now().UnixMilli()
	failed.Code = `ctx.log("before") error("broken", 0)`
	fake.Advance(time.Second)
	claimJob(t, r, failed)
	run(t, r, failed)

	finished := fake.Now().UnixMilli()
	want := []historyRow{
		{failed.RunID, failed.StartedAt, finished, "failed", "broken", `["before"]`, sql.NullInt64{}},
		{claim.RunID, claim.StartedAt, finished - 1000, "succeeded", "", `["one item"]`, sql.NullInt64{Int64: 1, Valid: true}},
	}
	if got := history(t, r, claim.ScriptID); !reflect.DeepEqual(got, want) {
		t.Fatalf("history = %+v, want %+v", got, want)
	}
}

func TestHistoryKeepsTheNewestRuns(t *testing.T) {
	r, fake, claim := fixture(t)
	var newest []string
	for range runner.HistorySize + 2 {
		claim.RunID, claim.StartedAt = r.NewID(), fake.Now().UnixMilli()
		claimJob(t, r, claim)
		run(t, r, claim)
		newest = append([]string{claim.RunID}, newest...)
		fake.Advance(time.Minute)
	}

	got := history(t, r, claim.ScriptID)
	ids := make([]string, len(got))
	for i, row := range got {
		ids[i] = row.ID
	}

	if !reflect.DeepEqual(ids, newest[:runner.HistorySize]) {
		t.Fatalf("kept %d runs %v, want the newest %d", len(ids), ids, runner.HistorySize)
	}
}

func TestRunOfDeletedScriptRecordsNothing(t *testing.T) {
	r, _, claim := fixture(t)
	if _, err := r.DB.Write.ExecContext(t.Context(), `DELETE FROM scripts WHERE id = ?`, claim.ScriptID); err != nil {
		t.Fatal(err)
	}

	run(t, r, claim)
	if got := history(t, r, claim.ScriptID); len(got) != 0 {
		t.Fatalf("history = %+v, want none", got)
	}
}
