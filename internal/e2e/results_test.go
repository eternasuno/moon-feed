package e2e

import (
	"database/sql"
	"encoding/xml"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/feed"
	"github.com/eternasuno/moon-feed/internal/item"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/worker"
)

const resultsPublication = "2026-12-01T08:00:00Z"

func TestResultsCurrentScript(t *testing.T) {
	t.Run("empty script passes through", func(t *testing.T) {
		f, id, upstream := resultsSetup(t)
		f.fetch(t)
		f.runOne(t)
		resultsRequireOutput(t, f, id, item.StatusProcessed, upstream, "")
		resultsRequireJobs(t, f)
	})

	t.Run("claim fixes which script runs", func(t *testing.T) {
		f, id, _ := resultsSetup(t)
		resultsSaveScript(t, f, id, `return {title = "before fetch"}`)
		resultsRequireJobs(t, f)
		f.fetch(t)
		queued := resultsOneJob(t, f)

		resultsSaveScript(t, f, id, `return {title = "at claim"}`)
		resultsRequireJobs(t, f, queued)
		claim := resultsClaim(t, f)
		claimed := resultsOneJob(t, f)
		if claimed.id != queued.id || !claimed.claimedAt.Valid {
			t.Fatalf("claimed job = %+v, want a claim for %s", claimed, queued.id)
		}

		resultsSaveScript(t, f, id, `return {title = "after claim"}`)
		resultsRequireJobs(t, f, claimed)
		result := f.worker.Exec.Run(f.ctx, claim.Request)
		resultsCommit(t, f, claim, result, true)
		resultsRequireOutput(t, f, id, item.StatusProcessed, resultsTitle("at claim"), "")
		resultsRequireJobs(t, f)
	})
}

func TestResultsExecutionResult(t *testing.T) {
	for _, tc := range []struct {
		name, body, message string
		status              item.Status
	}{
		{"valid item", `return {title = "processed"}`, "", item.StatusProcessed},
		{"nil", `return nil`, "", item.StatusFiltered},
		{"explicit error", `item.title = "mutated"; error("processor stopped")`, "processor stopped", item.StatusFailed},
		{"runtime error", `local missing; return missing.title`, "attempt to index", item.StatusFailed},
		{"resource limit", `while true do end`, "CPU step limit exceeded", item.StatusFailed},
		{"invalid return", `return false`, "must return an item or nil", item.StatusFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, id, upstream := resultsSetup(t)
			f.worker.Exec = sandbox.Runner{Limits: sandbox.Limits{CPU: 10_000}}
			resultsSaveScript(t, f, id, tc.body)
			f.fetch(t)
			f.runOne(t)

			want := upstream
			if tc.status == item.StatusProcessed {
				want = resultsTitle("processed")
			}

			resultsRequireOutput(t, f, id, tc.status, want, tc.message)
			resultsRequireJobs(t, f)
		})
	}
}

func TestResultsReturnValidation(t *testing.T) {
	for _, tc := range []struct {
		name, value, message string
		output               item.Item
	}{
		{name: "unchanged item", value: `item`},
		{name: "title only", value: `{title = "A"}`, output: resultsTitle("A")},
		{name: "valid pubDate", value: `{title = "A", pubDate = "2026-12-01T08:00:00Z"}`,
			output: item.Item{Title: "A", PubDate: resultsPublication, Categories: []string{}}},
		{name: "string", value: `"skip"`, message: "must return an item or nil"},
		{name: "unknown field", value: `{title = "A", foo = 1}`, message: "unknown field: foo"},
		{name: "wrong field type", value: `{title = 1}`, message: "wrong field type: title"},
		{name: "invalid pubDate", value: `{title = "A", pubDate = "yesterday"}`, message: "invalid pubDate"},
		{name: "missing title and description", value: `{link = "https://example.com/a"}`, message: "title and description both empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, id, upstream := resultsSetup(t)
			resultsSaveScript(t, f, id, `return `+tc.value)
			f.fetch(t)
			f.runOne(t)

			status, want := item.StatusProcessed, tc.output
			if tc.message != "" {
				status, want = item.StatusFailed, upstream
			} else if tc.value == "item" {
				want = upstream
			}

			resultsRequireOutput(t, f, id, status, want, tc.message)
			resultsRequireJobs(t, f)
		})
	}
}

func TestResultsCommit(t *testing.T) {
	t.Run("failed result and job removal commit together", func(t *testing.T) {
		f, id, upstream := resultsSetup(t)
		resultsSaveScript(t, f, id, `item.title = "mutated"; error("this run failed")`)
		f.fetch(t)
		claim := resultsClaim(t, f)
		claimed := resultsOneJob(t, f)
		result := f.worker.Exec.Run(f.ctx, claim.Request)

		resultsExecSQL(t, f, `CREATE TRIGGER reject_test_output BEFORE INSERT ON output_items
			BEGIN SELECT RAISE(ABORT, 'test output write failed'); END`)
		committed, err := f.worker.Commit(f.ctx, claim, result)
		if committed || err == nil || !strings.Contains(err.Error(), "test output write failed") {
			t.Fatalf("commit under write failure = (%t, %v)", committed, err)
		}

		resultsRequireJobs(t, f, claimed)
		resultsRequirePending(t, f, id, claim.TrackedItemID)
		resultsExecSQL(t, f, `DROP TRIGGER reject_test_output`)
		resultsCommit(t, f, claim, result, true)
		output := resultsRequireOutput(t, f, id, item.StatusFailed, upstream, "this run failed")
		if *output.Error != result.Error {
			t.Fatalf("stored error = %q, want this run's error %q", *output.Error, result.Error)
		}

		resultsRequireJobs(t, f)
		if ran, err := f.worker.RunOne(f.ctx); ran || err != nil {
			t.Fatalf("worker tried another job after failed result: (%t, %v)", ran, err)
		}

		resultsRequireJobs(t, f)
		if after := resultsRequireOutput(t, f, id, item.StatusFailed, upstream, "this run failed"); !reflect.DeepEqual(after, output) {
			t.Fatalf("failed output changed without a fetch: %+v to %+v", output, after)
		}
	})

	for _, removeFeed := range []bool{false, true} {
		name := "item left tracked items"
		if removeFeed {
			name = "feed deleted"
		}

		t.Run(name, func(t *testing.T) {
			f, id, _ := resultsSetup(t)
			f.fetch(t)
			claim := resultsClaim(t, f)
			result := f.worker.Exec.Run(f.ctx, claim.Request)
			var remaining []resultsJob
			if removeFeed {
				rec := f.request(t, http.MethodDelete, "/api/feeds/"+id, nil)
				if rec.Code != http.StatusNoContent {
					t.Fatalf("delete feed: %d %s", rec.Code, rec.Body.String())
				}
			} else {
				resultsRefetch(t, f, id, rssBody("Replacement"))
				replacement := resultsOneJob(t, f)
				if replacement.id == claim.JobID || replacement.trackedID == claim.TrackedItemID {
					t.Fatalf("replacement job = %+v, want a job for a different item", replacement)
				}

				remaining = append(remaining, replacement)
				resultsRequirePending(t, f, id, replacement.trackedID)
			}

			resultsRequireJobs(t, f, remaining...)
			resultsCommit(t, f, claim, result, false)
			resultsRequireJobs(t, f, remaining...)
			resultsRequireNoStoredOutput(t, f)
		})
	}
}

func TestResultsWritingOutput(t *testing.T) {
	for _, tc := range []struct {
		name, body, message string
		status              item.Status
	}{
		{"failed again", `error("second failure")`, "second failure", item.StatusFailed},
		{"processed", `return {title = "processed"}`, "", item.StatusProcessed},
		{"filtered", `item.title = "mutated"; return nil`, "", item.StatusFiltered},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, id, _ := resultsSetup(t)
			const firstTitle, secondTitle = "original X", "updated X"
			f.setUpstream(http.StatusOK, resultsXBody(firstTitle))
			resultsSaveScript(t, f, id, `error("first failure")`)
			f.fetch(t)
			original := resultsOneJob(t, f)
			f.runOne(t)
			first := resultsRequireOutput(t, f, id, item.StatusFailed, resultsXItem(firstTitle), "first failure")

			resultsSaveScript(t, f, id, tc.body)
			resultsRequireJobs(t, f)
			resultsRefetch(t, f, id, resultsXBody(secondTitle))
			pending := resultsItems(t, f, id)
			if len(pending) != 1 || pending[0].ID != original.trackedID || !pending[0].Processing || !reflect.DeepEqual(pending[0].Output, &first) {
				t.Fatalf("items before second commit = %+v, want the original item and output with a pending job", pending)
			}

			f.runOne(t)
			want := resultsXItem(secondTitle)
			if tc.status == item.StatusProcessed {
				want = resultsTitle("processed")
			}

			second := resultsRequireOutput(t, f, id, tc.status, want, tc.message)
			now := f.clock.Now().UnixMilli()
			if second.UpdatedAt != now || second.UpdatedAt <= first.UpdatedAt {
				t.Fatalf("updated time = %d, want %d after %d", second.UpdatedAt, now, first.UpdatedAt)
			}

			if tc.status == item.StatusFailed {
				if second.ID != first.ID || second.CreatedAt != first.CreatedAt {
					t.Fatalf("failed output identity changed from %s at %d to %s at %d", first.ID, first.CreatedAt, second.ID, second.CreatedAt)
				}
			} else if second.ID == first.ID || second.CreatedAt != now {
				t.Fatalf("replacement output = %s at %d, want new id and creation time %d", second.ID, second.CreatedAt, now)
			}

			resultsRequireJobs(t, f)
		})
	}
}

func TestResultsReentry(t *testing.T) {
	f, id, _ := resultsSetup(t)
	f.setUpstream(http.StatusOK, resultsXBody("first X"))
	resultsSaveScript(t, f, id, `error("initial failure")`)
	f.fetch(t)
	f.runOne(t)
	initial := resultsRequireOutput(t, f, id, item.StatusFailed, resultsXItem("first X"), "initial failure")
	resultsRequireRSS(t, f, id, initial.ID, "first X")

	resultsSaveScript(t, f, id, `return item`)
	resultsRefetch(t, f, id, resultsXBody("stale X"))
	j1 := resultsClaim(t, f)
	resultsRequireItem(t, j1.Request.Item, resultsXItem("stale X"))
	resultsRefetch(t, f, id, rssBody("Replacement"))
	replacement := resultsOneJob(t, f)
	if replacement.id == j1.JobID || replacement.trackedID == j1.TrackedItemID {
		t.Fatalf("job after X left = %+v, want a job for a different item", replacement)
	}

	resultsRequirePending(t, f, id, replacement.trackedID)
	resultsRequireNoStoredOutput(t, f)

	resultsRefetch(t, f, id, resultsXBody("fresh X"))
	queued := resultsOneJob(t, f)
	if queued.id == j1.JobID || queued.trackedID == j1.TrackedItemID || queued.claimedAt.Valid {
		t.Fatalf("re-entry job = %+v, want new unclaimed job after %+v", queued, j1)
	}

	stale := f.worker.Exec.Run(f.ctx, j1.Request)
	resultsCommit(t, f, j1, stale, false)
	resultsRequireJobs(t, f, queued)
	resultsRequirePending(t, f, id, queued.trackedID)

	f.runOne(t)
	fresh := resultsRequireOutput(t, f, id, item.StatusProcessed, resultsXItem("fresh X"), "")
	if fresh.ID == initial.ID {
		t.Fatalf("re-entry reused output id %q", fresh.ID)
	}

	resultsRequireRSS(t, f, id, fresh.ID, "fresh X")
	resultsRequireJobs(t, f)
}

func resultsSetup(t *testing.T) (*fixture, string, item.Item) {
	t.Helper()

	f := newFixture(t)
	body := strings.Replace(rssBody("Original"), "</item>", `
		<description>Upstream description</description><category>News</category>
		<pubDate>Tue, 01 Dec 2026 08:00:00 GMT</pubDate></item>`, 1)
	f.setUpstream(http.StatusOK, body)
	upstream := item.Item{
		Title: "Original", Link: "https://example.test/items/Original", Description: "Upstream description",
		Categories: []string{"News"}, PubDate: resultsPublication,
	}

	return f, f.createFeed(t), upstream
}

func resultsTitle(title string) item.Item {
	return item.Item{Title: title, Categories: []string{}}
}

func resultsXBody(title string) string {
	return strings.Replace(rssBody("X"), "<title>X</title>", "<title>"+title+"</title>", 1)
}

func resultsXItem(title string) item.Item {
	return item.Item{Title: title, Link: "https://example.test/items/X", Categories: []string{}}
}

func resultsSaveScript(t *testing.T, f *fixture, id, body string) {
	t.Helper()

	code := "function process(item)\n" + body + "\nend"
	rec := f.request(t, http.MethodPut, "/api/feeds/"+id+"/processor", map[string]string{"code": code})
	saved := decodeBody[map[string]string](t, rec, http.StatusOK)
	if saved["code"] != code {
		t.Fatalf("saved code = %q, want %q", saved["code"], code)
	}
}

func resultsRefetch(t *testing.T, f *fixture, id, body string) {
	t.Helper()

	f.setUpstream(http.StatusOK, body)
	f.advanceToFetch(t, id)
	f.fetch(t)
}

func resultsItems(t *testing.T, f *fixture, id string) []feed.TrackedItem {
	t.Helper()

	rec := f.request(t, http.MethodGet, "/api/feeds/"+id+"/items", nil)

	return decodeBody[[]feed.TrackedItem](t, rec, http.StatusOK)
}

func resultsRequireOutput(t *testing.T, f *fixture, id string, status item.Status, want item.Item, message string) feed.Output {
	t.Helper()

	tracked := resultsItems(t, f, id)
	if len(tracked) != 1 || tracked[0].Processing || tracked[0].Output == nil {
		t.Fatalf("tracked items = %+v, want one completed item with output", tracked)
	}

	output := *tracked[0].Output
	if output.ID == "" || output.Status != status {
		t.Fatalf("output = %+v, want an id and status %s", output, status)
	}

	resultsRequireItem(t, output.Item, want)
	if message == "" {
		if output.Error != nil {
			t.Fatalf("output error = %q, want null", *output.Error)
		}
	} else {
		if output.Error == nil {
			t.Fatalf("output error is null, want text containing %q", message)
		}

		if !strings.Contains(*output.Error, message) {
			t.Fatalf("output error = %q, want text containing %q", *output.Error, message)
		}
	}

	return output
}

func resultsRequireItem(t *testing.T, got, want item.Item) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("item = %#v, want %#v", got, want)
	}
}

func resultsRequirePending(t *testing.T, f *fixture, id, trackedID string) {
	t.Helper()

	tracked := resultsItems(t, f, id)
	if len(tracked) != 1 || tracked[0].ID != trackedID || !tracked[0].Processing || tracked[0].Output != nil {
		t.Fatalf("tracked items = %+v, want only pending item %s without output", tracked, trackedID)
	}
}

func resultsClaim(t *testing.T, f *fixture) *worker.Claim {
	t.Helper()

	claim, err := f.worker.Claim(f.ctx)
	if err != nil || claim == nil {
		t.Fatalf("claim = (%v, %v), want a job", claim, err)
	}

	return claim
}

func resultsCommit(t *testing.T, f *fixture, claim *worker.Claim, result sandbox.Result, want bool) {
	t.Helper()

	if committed, err := f.worker.Commit(f.ctx, claim, result); err != nil || committed != want {
		t.Fatalf("commit job %s = (%t, %v), want (%t, nil)", claim.JobID, committed, err, want)
	}
}

type resultsJob struct {
	id, trackedID, input string
	createdAt            int64
	claimedAt            sql.NullInt64
}

func resultsJobs(t *testing.T, f *fixture) []resultsJob {
	t.Helper()

	rows, err := f.db.Read.QueryContext(f.ctx, `SELECT id, tracked_item_id, input_json, created_at, claimed_at FROM jobs ORDER BY id`)
	if err != nil {
		t.Fatalf("read jobs: %v", err)
	}
	defer rows.Close()

	var jobs []resultsJob
	for rows.Next() {
		var job resultsJob
		if err := rows.Scan(&job.id, &job.trackedID, &job.input, &job.createdAt, &job.claimedAt); err != nil {
			t.Fatalf("scan job: %v", err)
		}

		jobs = append(jobs, job)
	}

	if err := rows.Err(); err != nil {
		t.Fatalf("iterate jobs: %v", err)
	}

	return jobs
}

func resultsOneJob(t *testing.T, f *fixture) resultsJob {
	t.Helper()

	jobs := resultsJobs(t, f)
	if len(jobs) != 1 {
		t.Fatalf("jobs = %+v, want exactly one", jobs)
	}

	return jobs[0]
}

func resultsRequireJobs(t *testing.T, f *fixture, want ...resultsJob) {
	t.Helper()

	if got := resultsJobs(t, f); !slices.Equal(got, want) {
		t.Fatalf("jobs = %+v, want %+v", got, want)
	}
}

func resultsExecSQL(t *testing.T, f *fixture, query string) {
	t.Helper()

	if err := f.db.WriteTx(f.ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(f.ctx, query)

		return err
	}); err != nil {
		t.Fatalf("execute test SQL: %v", err)
	}
}

func resultsRequireNoStoredOutput(t *testing.T, f *fixture) {
	t.Helper()

	var count int
	err := f.db.Read.QueryRowContext(f.ctx, `SELECT COUNT(*) FROM output_items`).Scan(&count)
	if err != nil || count != 0 {
		t.Fatalf("output row count = (%d, %v), want (0, nil)", count, err)
	}
}

func resultsRequireRSS(t *testing.T, f *fixture, id, guid, title string) {
	t.Helper()

	rec := f.request(t, http.MethodGet, "/feeds/"+id+".xml", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("read output RSS: %d %s", rec.Code, rec.Body.String())
	}

	var doc struct {
		Items []struct {
			GUID  string `xml:"guid"`
			Title string `xml:"title"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode output RSS: %v", err)
	}

	if len(doc.Items) != 1 || doc.Items[0].GUID != guid || doc.Items[0].Title != title {
		t.Fatalf("RSS items = %+v, want a single item with GUID %q and title %q", doc.Items, guid, title)
	}
}
