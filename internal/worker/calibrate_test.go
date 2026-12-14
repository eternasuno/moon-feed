//go:build calibrate && unix

package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/sandbox"
)

const calibrationMiB = 1 << 20

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "worker-calibrate" {
		_, stop := sampleCalibrationMemory()
		code := Main()
		fmt.Fprintf(os.Stderr, "peak_go_bytes=%d\n", stop())
		os.Exit(code)
	}

	if len(os.Args) == 4 && os.Args[1] == "parent-calibrate" {
		os.Exit(calibrateParent(os.Args[2], os.Args[3] == "true"))
	}

	os.Exit(m.Run())
}

func sampleCalibrationMemory() (uint64, func() uint64) {
	baseline := memoryInUse()
	stop := make(chan struct{})
	result := make(chan uint64, 1)
	ticker := time.NewTicker(5 * time.Millisecond)
	go func() {
		defer ticker.Stop()
		peak := baseline
		for {
			select {
			case <-ticker.C:
				peak = max(peak, memoryInUse())
			case <-stop:
				result <- max(peak, memoryInUse())

				return
			}
		}
	}()

	return baseline, func() uint64 {
		close(stop)

		return <-result
	}
}

type calibrationSpawner struct {
	ExecSpawner
	process Process
}

func (s *calibrationSpawner) Spawn() (Process, error) {
	process, err := s.ExecSpawner.Spawn()
	s.process = process

	return process, err
}

type calibrationWorkload struct {
	name, code, wantOutcome string
	vmMiB                   uint64
	measureParent, wantFeed bool
}

type calibrationSample struct {
	Outcome                       string
	Watchdog                      bool
	RSS, GoPeak, Parent, XMLBytes uint64
}

func TestCalibrate(t *testing.T) {
	server := calibrationServer()
	defer server.Close()
	feeds := make([]model.Feed, 8)
	for i := range feeds {
		id := fmt.Sprintf("feed-%d", i+1)
		feeds[i] = model.Feed{ID: id, Name: id, URL: server.URL + "/feeds/" + id, MaxItems: 200}
	}

	fetchHTML := fmt.Sprintf(`local page = assert(ctx.http.fetch(%q))
		assert(page.status == 200)
		local html = page.body
	`, server.URL+"/article")
	extract := fetchHTML + `assert(ctx.html.extract(html, page.url)); ` + calibrationEmpty
	selectCSS := fetchHTML + `
		local links = assert(ctx.html.select(html, "a[href]", "href"))
		local paragraphs = assert(ctx.html.select(html, "p"))
		assert(#links > 0 and #paragraphs > 0)
	` + calibrationEmpty
	bigFetch := fmt.Sprintf(`
		local page = assert(ctx.http.fetch(%q))
		assert(page.status == 200 and #page.body == 5 * 1024 * 1024)
		local body, t = page.body, {}
		for i = 1, 4 do t[i] = body .. i end
		assert(#t == 4)
	`, server.URL+"/body") + calibrationEmpty
	workloads := []calibrationWorkload{
		{name: "empty", code: calibrationEmpty, vmMiB: 128, wantOutcome: "ok"},
		{name: "extract 5 MiB", code: extract, vmMiB: 128, wantOutcome: "ok"},
		{name: "select 5 MiB", code: selectCSS, vmMiB: 128, wantOutcome: "ok"},
		{name: "feeds", code: calibrationFeeds, vmMiB: 128, wantOutcome: "ok"},
		{name: "big fetch", code: bigFetch, vmMiB: 128, wantOutcome: "ok"},
		{name: "large result", code: calibrationLargeResult, vmMiB: 128, measureParent: true, wantOutcome: "ok"},
		{name: "large result trial", code: calibrationLargeResult, vmMiB: 128, measureParent: true, wantFeed: true, wantOutcome: "ok"},
		{name: "extract 5 MiB", code: extract, vmMiB: 16, wantOutcome: "ok"},
		{name: "large result", code: calibrationLargeResult, vmMiB: 16, measureParent: true, wantOutcome: "memory limit exceeded"},
		{name: "extract 5 MiB", code: extract, vmMiB: 512, wantOutcome: "ok"},
		{name: "large result", code: calibrationLargeResult, vmMiB: 512, measureParent: true, wantOutcome: "ok"},
	}

	t.Logf("%-22s %6s %51s %10s %10s %10s %10s %10s", "Workload", "VM MiB", "Outcome", "RSS MiB", "Go MiB", "Kill MiB", "Parent MiB", "XML MiB")
	for _, workload := range workloads {
		var samples [3]calibrationSample
		for i := range samples {
			if workload.measureParent {
				samples[i] = runParentCalibration(t, workload)
			} else {
				samples[i] = measureCalibration(t, workload, feeds)
			}
		}

		logCalibration(t, workload, samples)
	}

	var concurrent [2][3]calibrationSample
	for pair := range concurrent[0] {
		start := make(chan struct{})
		var done [2]chan calibrationSample
		for i := range done {
			done[i] = make(chan calibrationSample, 1)
			go func() {
				<-start
				done[i] <- measureCalibration(t, workloads[1], feeds)
			}()
		}

		close(start)
		for i := range done {
			concurrent[i][pair] = <-done[i]
		}
	}

	for i, samples := range concurrent {
		workload := workloads[1]
		workload.name = fmt.Sprintf("concurrent extract %d", i+1)
		logCalibration(t, workload, samples)
	}
}

func calibrateParent(vm string, wantFeed bool) int {
	vmMiB, err := strconv.ParseUint(vm, 10, 64)
	if err == nil {
		workload := calibrationWorkload{name: "large result", code: calibrationLargeResult, vmMiB: vmMiB, measureParent: true, wantFeed: wantFeed}
		var sample calibrationSample
		sample, err = runCalibration(context.Background(), workload, nil)
		if err == nil {
			err = json.NewEncoder(os.Stdout).Encode(sample)
		}
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	return 0
}

func runParentCalibration(t *testing.T, workload calibrationWorkload) calibrationSample {
	t.Helper()
	// Linux can include the spawning process's memory in the worker's RSS high-water mark.
	// Decode each large result in a fresh parent so it cannot skew subsequent workers.
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), executable, "parent-calibrate", strconv.FormatUint(workload.vmMiB, 10), strconv.FormatBool(workload.wantFeed))
	cmd.Stderr = os.Stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("calibrate %s at %d MiB: %v", workload.name, workload.vmMiB, err)
	}

	var sample calibrationSample
	if err := json.Unmarshal(output, &sample); err != nil {
		t.Fatal(err)
	}

	return sample
}

func measureCalibration(t *testing.T, workload calibrationWorkload, feeds []model.Feed) calibrationSample {
	t.Helper()
	sample, err := runCalibration(t.Context(), workload, feeds)
	if err != nil {
		t.Errorf("%s: %v", workload.name, err)
	}

	return sample
}

func runCalibration(ctx context.Context, workload calibrationWorkload, feeds []model.Feed) (calibrationSample, error) {
	limits := sandbox.DefaultLimits
	limits.Memory = workload.vmMiB * calibrationMiB
	start := Start{Code: workload.code, Limits: limits, AllowPrivate: true, SelfURL: "https://example.test/rss/calibration.xml", WantFeed: workload.wantFeed}
	if workload.name == "feeds" {
		start.Feeds = feeds
	}

	spawner := &calibrationSpawner{ExecSpawner: ExecSpawner{Subcommand: "worker-calibrate"}}
	client := Client{Spawner: spawner}
	var baseline uint64
	var stop func() uint64
	if workload.measureParent {
		debug.FreeOSMemory()
		baseline, stop = sampleCalibrationMemory()
	}

	res := client.Run(ctx, nil, start)
	sample := calibrationSample{Outcome: "ok"}
	if stop != nil {
		sample.Parent = stop() - baseline
		sample.XMLBytes = uint64(len(res.XML))
		runtime.KeepAlive(res.XML)
		runtime.KeepAlive(res.Feed)
	}

	if res.Err != nil {
		sample.Outcome = res.Err.Error()
	} else if err := checkCalibrationRSS(workload, res); err != nil {
		return sample, err
	}

	if spawner.process == nil {
		return sample, fmt.Errorf("failed to spawn worker: %w", res.Err)
	}

	state := spawner.process.(*execProcess).cmd.ProcessState
	sample.RSS = uint64(state.SysUsage().(*syscall.Rusage).Maxrss)
	if runtime.GOOS == "linux" {
		sample.RSS *= 1024
	}

	diagnostics := spawner.process.Diagnostics()
	if state.ExitCode() == ExitMemory {
		sample.Watchdog = true
	} else {
		for line := range strings.Lines(diagnostics) {
			if value, ok := strings.CutPrefix(line, "peak_go_bytes="); ok {
				sample.GoPeak, _ = strconv.ParseUint(strings.TrimSpace(value), 10, 64)
			}
		}

		if sample.GoPeak == 0 {
			return sample, fmt.Errorf("missing worker memory sample (exit %d): %q", state.ExitCode(), diagnostics)
		}
	}

	return sample, nil
}

func checkCalibrationRSS(workload calibrationWorkload, result Result) error {
	count, title := 0, "Calibration"
	if workload.measureParent {
		count, title = 2000, "River reports"
	}

	if result.ItemCount != count || !bytes.Contains(result.XML, []byte("<title>"+title+"</title>")) {
		return fmt.Errorf("unexpected RSS for %s: got %d items, want %d and title %q", workload.name, result.ItemCount, count, title)
	}

	if workload.wantFeed && (result.Feed == nil || len(result.Feed.Items) != count || result.Feed.Title != title) {
		return fmt.Errorf("unexpected decoded feed for %s: want %d items and title %q", workload.name, count, title)
	}

	return nil
}

func logCalibration(t *testing.T, workload calibrationWorkload, samples [3]calibrationSample) {
	t.Helper()
	var rss, goPeak, parent, xmlBytes uint64
	var outcomes []string
	counts := make(map[string]int)
	for _, sample := range samples {
		rss = max(rss, sample.RSS)
		goPeak = max(goPeak, sample.GoPeak)
		parent = max(parent, sample.Parent)
		xmlBytes = max(xmlBytes, sample.XMLBytes)
		if sample.Outcome != workload.wantOutcome {
			t.Errorf("%s at %d MiB: outcome = %q, want %q", workload.name, workload.vmMiB, sample.Outcome, workload.wantOutcome)
		}

		outcome := sample.Outcome
		if sample.Watchdog {
			outcome += " (watchdog kill)"
		}

		if counts[outcome] == 0 {
			outcomes = append(outcomes, outcome)
		}

		counts[outcome]++
	}

	for i, outcome := range outcomes {
		outcomes[i] = fmt.Sprintf("%s [%d/3]", outcome, counts[outcome])
	}

	_, kill := memoryThresholds(workload.vmMiB * calibrationMiB)
	goMiB, parentMiB, xmlMiB := "-", "-", "-"
	if goPeak > 0 {
		goMiB = fmt.Sprintf("%.2f", float64(goPeak)/calibrationMiB)
	}

	if workload.measureParent {
		parentMiB = fmt.Sprintf("%.2f", float64(parent)/calibrationMiB)
	}

	if xmlBytes > 0 {
		xmlMiB = fmt.Sprintf("%.2f", float64(xmlBytes)/calibrationMiB)
	}

	t.Logf("%-22s %6d %51s %10.2f %10s %10.2f %10s %10s", workload.name, workload.vmMiB,
		strings.Join(outcomes, "; "), float64(rss)/calibrationMiB, goMiB, float64(kill)/calibrationMiB, parentMiB, xmlMiB)
}

func calibrationServer() *httptest.Server {
	html := calibrationHTML()
	rss := calibrationRSS()
	body := strings.Repeat("x", 5*calibrationMiB)
	mux := http.NewServeMux()
	mux.HandleFunc("/article", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, html)
	})
	mux.HandleFunc("/feeds/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
		_, _ = io.WriteString(w, rss)
	})
	mux.HandleFunc("/body", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = io.WriteString(w, body)
	})

	return httptest.NewServer(mux)
}

func calibrationHTML() string {
	const prefix = `<!doctype html><html lang="en"><head><title>Restoring the riverfront</title></head><body><main><article><h1>Restoring the riverfront</h1>`
	const suffix = `</article></main></body></html>`
	const section = `<div class="section"><div class="prose">
		<p>The riverfront restoration team recorded rising water levels after the winter rains. Surveyors returned in spring to compare erosion around the trail and check how the new planting beds were holding up.</p>
		<p>Residents reviewed the <a href="/reports/%06d">field report</a> at a public meeting. They asked the city to keep the trail open during repairs and to publish water quality results throughout the summer.</p>
		<p>The next phase will add shade trees along the paths and rebuild parts of the riverbank where storms stripped away soil. Volunteers will collect photographs at the same sites each month.</p>
	</div></div>`
	var html strings.Builder
	html.Grow(5 * calibrationMiB)
	html.WriteString(prefix)
	for i := 1; html.Len()+len(section)+len(suffix) <= 5*calibrationMiB; i++ {
		fmt.Fprintf(&html, section, i)
	}

	html.WriteString(suffix)

	return html.String()
}

func calibrationRSS() string {
	const items = 200
	var rss strings.Builder
	rss.Grow(4 * calibrationMiB)
	rss.WriteString(`<?xml version="1.0"?><rss version="2.0"><channel><title>River news</title><link>https://example.test/</link><description>Local reporting</description>`)
	for i := 1; i <= items; i++ {
		fmt.Fprintf(&rss, `<item><guid isPermaLink="false">%d</guid><title>River report %d</title><description>`, i, i)
		const paragraph = "Surveyors collected water samples along the restored riverbank and compared their readings with the previous month's report. "
		for range (4*calibrationMiB/items - 100) / len(paragraph) {
			rss.WriteString(paragraph)
		}

		rss.WriteString(`</description></item>`)
	}

	rss.WriteString(`</channel></rss>`)

	return rss.String()
}

const calibrationEmpty = `return {title = "Calibration", link = "https://example.test/", description = "Updates", items = {}}`

const calibrationFeeds = `
	local feeds = ctx.feeds()
	assert(#feeds == 8)
	for _, feed in ipairs(feeds) do assert(#feed.items == 200) end
` + calibrationEmpty

const calibrationLargeResult = `
	local items = {}
	local description = string.rep("a", 30 * 1024 - 5)
	for i = 1, 2000 do
		items[i] = {
			guid = tostring(i), title = "River report " .. i, link = "https://example.test/report/" .. i,
			description = description .. string.format("%05d", i), pubDate = 0,
		}
	end
	return {title = "River reports", link = "https://example.test/", description = "Local reporting", items = items}
`
