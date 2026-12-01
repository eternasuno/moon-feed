package worker_test

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/clock"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/worker"
)

type storedOutput struct {
	id        string
	status    item.Status
	content   item.Item
	message   sql.NullString
	createdAt int64
	updatedAt int64
}

func readOutput(t *testing.T, p *worker.Pool, trackedID string) storedOutput {
	t.Helper()
	var out storedOutput
	var body string
	err := p.DB.Read.QueryRowContext(t.Context(), `SELECT id, status, item_json, error, created_at, updated_at
		FROM output_items WHERE tracked_item_id = ?`, trackedID).
		Scan(&out.id, &out.status, &body, &out.message, &out.createdAt, &out.updatedAt)
	if err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal([]byte(body), &out.content); err != nil {
		t.Fatal(err)
	}

	return out
}

func commitResult(t *testing.T, p *worker.Pool, claim *worker.Claim, res sandbox.Result, want bool) {
	t.Helper()
	if got, err := p.Commit(t.Context(), claim, res); err != nil || got != want {
		t.Fatalf("Commit = %t, %v, want %t, nil", got, err, want)
	}
}

func rowCount(t *testing.T, p *worker.Pool, query string) int {
	t.Helper()
	var count int
	if err := p.DB.Read.QueryRowContext(t.Context(), query).Scan(&count); err != nil {
		t.Fatal(err)
	}

	return count
}

func TestCommitProcessed(t *testing.T) {
	p, c, feedID := newPool(t)
	trackedID := seedTracked(t, p, feedID, "id:a")
	jobID := seedJob(t, p, trackedID, item.Item{Title: "upstream"})
	res := sandbox.Result{Status: item.StatusProcessed, Error: "unused", Output: item.Item{
		Title: "processed", Description: "<script>bad</script><b>ok</b>", Categories: []string{},
	}}
	commitResult(t, p, takeJob(t, p), res, true)

	out := readOutput(t, p, trackedID)
	if out.id == "" || out.id == jobID || out.id == trackedID || out.message.Valid || out.status != item.StatusProcessed {
		t.Fatalf("unexpected processed output: %+v", out)
	}

	if out.content.Title != "processed" || out.content.Description != "<b>ok</b>" {
		t.Fatalf("unexpected content: %+v", out.content)
	}

	now := clock.Millis(c.Now())
	if out.createdAt != now || out.updatedAt != now || rowCount(t, p, `SELECT COUNT(*) FROM jobs`) != 0 {
		t.Fatalf("unexpected timestamps or remaining job: %+v", out)
	}
}

func TestCommitFilteredUsesStoredJobInput(t *testing.T) {
	p, _, feedID := newPool(t)
	trackedID := seedTracked(t, p, feedID, "id:a")
	seedJob(t, p, trackedID, item.Item{Title: strings.Repeat("a", 5000), Description: "<script>bad</script><b>ok</b>"})
	claim := takeJob(t, p)
	claim.Request.Item.Description = "changed locally"
	res := sandbox.Result{Status: item.StatusFiltered, Output: item.Item{Description: "executor output"}, Error: "unused"}
	commitResult(t, p, claim, res, true)

	out := readOutput(t, p, trackedID)
	if out.status != item.StatusFiltered || out.message.Valid || out.content.Description != "<b>ok</b>" {
		t.Fatalf("unexpected filtered output: %+v", out)
	}

	if out.content.Title != item.Truncate(item.Item{Title: strings.Repeat("a", 5000)}).Title || out.content.Categories == nil {
		t.Fatal("stored input was not normalized")
	}
}

func TestCommitFailureUpdatesPreviousFailure(t *testing.T) {
	p, c, feedID := newPool(t)
	trackedID := seedTracked(t, p, feedID, "id:a")
	seedJob(t, p, trackedID, item.Item{Title: "first input"})
	commitResult(t, p, takeJob(t, p), sandbox.Result{Status: item.StatusFailed, Error: "first error"}, true)
	before := readOutput(t, p, trackedID)
	if before.status != item.StatusFailed || before.content.Title != "first input" || before.message.String != "first error" {
		t.Fatalf("unexpected first failure: %+v", before)
	}

	c.Advance(time.Minute)
	seedJob(t, p, trackedID, item.Item{Title: "new input", Content: "<script>bad</script><b>kept</b>"})
	commitResult(t, p, takeJob(t, p), sandbox.Result{Status: item.StatusFailed, Error: "new error"}, true)
	after := readOutput(t, p, trackedID)
	if after.status != item.StatusFailed || after.id != before.id || after.createdAt != before.createdAt || after.updatedAt != clock.Millis(c.Now()) {
		t.Fatalf("failure identity or timestamps changed incorrectly: before %+v, after %+v", before, after)
	}

	if after.content.Title != "new input" || after.content.Content != "<b>kept</b>" || after.message.String != "new error" {
		t.Fatalf("unexpected repeated failure: %+v", after)
	}
}

func TestCommitProcessedReplacesPreviousFailure(t *testing.T) {
	p, c, feedID := newPool(t)
	trackedID := seedTracked(t, p, feedID, "id:a")
	seedJob(t, p, trackedID, item.Item{Title: "first input"})
	commitResult(t, p, takeJob(t, p), sandbox.Result{Status: item.StatusFailed, Error: "error"}, true)
	before := readOutput(t, p, trackedID)

	c.Advance(time.Minute)
	seedJob(t, p, trackedID, item.Item{Title: "new input"})
	commitResult(t, p, takeJob(t, p), sandbox.Result{Status: item.StatusProcessed, Output: item.Item{Title: "processed"}}, true)
	after := readOutput(t, p, trackedID)
	now := clock.Millis(c.Now())
	if after.id == "" || after.id == before.id || after.createdAt != now || after.updatedAt != now {
		t.Fatalf("replacement identity or timestamps wrong: before %+v, after %+v", before, after)
	}

	if after.status != item.StatusProcessed || after.message.Valid || after.content.Title != "processed" {
		t.Fatalf("unexpected replacement: %+v", after)
	}
}

func TestCommitDiscardsJobAfterItemRemoval(t *testing.T) {
	p, _, feedID := newPool(t)
	trackedID := seedTracked(t, p, feedID, "id:a")
	seedJob(t, p, trackedID, item.Item{Title: "upstream"})
	claim := takeJob(t, p)
	execSQL(t, p, `DELETE FROM tracked_items WHERE id = ?`, trackedID)
	commitResult(t, p, claim, sandbox.Result{Status: item.StatusProcessed, Output: item.Item{Title: "late"}}, false)

	if count := rowCount(t, p, `SELECT COUNT(*) FROM output_items`); count != 0 {
		t.Fatalf("late result produced %d rows", count)
	}
}

func TestCommitOldJobCannotAffectReenteredItem(t *testing.T) {
	p, _, feedID := newPool(t)
	oldTracked := seedTracked(t, p, feedID, "id:a")
	seedJob(t, p, oldTracked, item.Item{Title: "old input"})
	old := takeJob(t, p)
	execSQL(t, p, `DELETE FROM tracked_items WHERE id = ?`, oldTracked)
	newTracked := seedTracked(t, p, feedID, "id:a")
	newJob := seedJob(t, p, newTracked, item.Item{Title: "new input"})
	late := sandbox.Result{Status: item.StatusProcessed, Output: item.Item{Title: "late"}}
	commitResult(t, p, old, late, false)
	if rowCount(t, p, `SELECT COUNT(*) FROM output_items`) != 0 {
		t.Fatal("late result wrote an output before the new job committed")
	}

	claim := takeJob(t, p)
	if claim.JobID != newJob {
		t.Fatalf("claimed %s, want %s", claim.JobID, newJob)
	}

	commitResult(t, p, claim, sandbox.Result{Status: item.StatusProcessed, Output: claim.Request.Item}, true)
	commitResult(t, p, old, late, false)
	if out := readOutput(t, p, newTracked); out.content.Title != "new input" || out.id == "" {
		t.Fatalf("unexpected output for reentered item: %+v", out)
	}
}
