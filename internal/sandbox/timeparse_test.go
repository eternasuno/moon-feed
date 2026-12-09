package sandbox_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eternasuno/moon-feed/internal/sandbox"
)

func TestTimeParseReturnsUnixMilliseconds(t *testing.T) {
	const (
		localDateTime = `"2006-01-02 15:04:05"`
		rfc3339       = `"2006-01-02T15:04:05Z07:00"`
		abbreviation  = `"2006-01-02 15:04:05 MST"`
		localText     = `"2026-12-08 16:23:43"`
		cstText       = `"2026-12-08 16:23:43 CST"`
		shanghai      = `, {tz = "Asia/Shanghai"}`
	)
	utcMorning := time.Date(2026, time.December, 8, 8, 23, 43, 0, time.UTC)
	utcAfternoon := time.Date(2026, time.December, 8, 16, 23, 43, 0, time.UTC)
	cases := []struct {
		name string
		args string
		want time.Time
	}{
		{"IANA zone", localText + `, ` + localDateTime + shanghai, utcMorning},
		{"default UTC", localText + `, ` + localDateTime, utcAfternoon},
		{"RFC3339 Z", `"2026-12-08T08:23:43Z", ` + rfc3339, utcMorning},
		{"RFC3339 numeric offset", `"2026-12-08T16:23:43+08:00", ` + rfc3339, utcMorning},
		{"numeric offset overrides tz", `"2026-12-08T16:23:43+08:00", ` + rfc3339 + `, {tz = "America/New_York"}`, utcMorning},
		{"implicit fractional seconds", `"2026-12-08 08:23:43.5", ` + localDateTime, utcMorning.Add(500 * time.Millisecond)},
		{"RFC1123Z", `"Tue, 08 Dec 2026 16:23:43 +0800", "Mon, 02 Jan 2006 15:04:05 -0700"`, utcMorning},
		{"CST without a matching zone", cstText + `, ` + abbreviation, utcAfternoon},
		{"CST in Shanghai", cstText + `, ` + abbreviation + shanghai, utcMorning},
		{"CST in Chicago", cstText + `, ` + abbreviation + `, {tz = "America/Chicago"}`, utcAfternoon.Add(6 * time.Hour)},
		{"Etc offset zone", localText + `, ` + localDateTime + `, {tz = "Etc/GMT-8"}`, utcMorning},
		{"before Unix epoch", `"1969-12-31 23:59:59", ` + localDateTime, time.Date(1969, time.December, 31, 23, 59, 59, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code := `local value, err = ctx.time.parse(` + tc.args + `) return {value = value, err = err}`
			result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
			want := map[string]any{"value": tc.want.UnixMilli()}
			if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
				t.Fatalf("Run = %+v, want %v", result, want)
			}
		})
	}
}

func TestTimeParseReturnsOrdinaryFailures(t *testing.T) {
	cases := map[string]string{
		"layout mismatch":   `"08/12/2026"`,
		"out-of-range date": `"2026-02-30"`,
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			code := `local value, err = ctx.time.parse(` + text + `, "2006-01-02") return {missing = value == nil, err = err}`
			result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
			value, _ := result.Value.(map[string]any)
			message, _ := value["err"].(string)
			if result.Err != nil || value["missing"] != true || !strings.HasPrefix(message, "invalid time: ") {
				t.Fatalf("Run = %+v, want nil and a message starting with %q", result, "invalid time: ")
			}
		})
	}
}

func TestTimeParseRejectsTextOver256Bytes(t *testing.T) {
	code := `
		local text = string.rep("é", 128) .. "x"
		local value, err = ctx.time.parse(text, "2006-01-02")
		return {missing = value == nil, err = err}
	`
	result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
	want := map[string]any{"missing": true, "err": "invalid time: text too long"}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}
}

func TestTimeParseReusesZoneAcrossCalls(t *testing.T) {
	code := `
		local opts = {tz = "Asia/Shanghai"}
		local a = ctx.time.parse("2026-12-08 16:23:43", "2006-01-02 15:04:05", opts)
		local b = ctx.time.parse("2026-07-01 08:00:00", "2006-01-02 15:04:05", opts)
		return {a = a, b = b}`
	result := sandbox.Run(t.Context(), code, &fakeHost{}, sandbox.DefaultLimits)
	want := map[string]any{
		"a": time.Date(2026, time.December, 8, 8, 23, 43, 0, time.UTC).UnixMilli(),
		"b": time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC).UnixMilli(),
	}
	if result.Err != nil || !reflect.DeepEqual(result.Value, want) {
		t.Fatalf("Run = %+v, want %v", result, want)
	}
}

func TestTimeParseRejectsInvalidArguments(t *testing.T) {
	const dateArgs = `"2026-12-08", "2006-01-02"`
	cases := map[string]string{
		`ctx.time.parse()`:                                                    "2 arguments needed",
		`ctx.time.parse("2026-12-08")`:                                        "2 arguments needed",
		`ctx.time.parse("2026", string.rep("2", 257))`:                        "layout exceeds 256 bytes",
		`ctx.time.parse(` + dateArgs + `, {tz = "localtime"})`:                "unknown time zone",
		`ctx.time.parse(` + dateArgs + `, {tz = "./UTC"})`:                    "unknown time zone",
		`ctx.time.parse(` + dateArgs + `, {tz = "Asia/../UTC"})`:              "unknown time zone",
		`ctx.time.parse(` + dateArgs + `, {tz = "/etc/UTC"})`:                 "unknown time zone",
		`ctx.time.parse(` + dateArgs + `, {tz = "A" .. string.rep("b", 64)})`: "unknown time zone",
		`ctx.time.parse(1, "2006-01-02")`:                                     "ctx.time.parse requires text and layout strings",
		`ctx.time.parse("2026-12-08", 1)`:                                     "ctx.time.parse requires text and layout strings",
		`ctx.time.parse(` + dateArgs + `, true)`:                              "options must be a table",
		`ctx.time.parse(` + dateArgs + `, {x = true})`:                        `unknown option "x"`,
		`ctx.time.parse(` + dateArgs + `, {tz = 1})`:                          `invalid option "tz"`,
		`ctx.time.parse(` + dateArgs + `, {tz = ""})`:                         "unknown time zone",
		`ctx.time.parse(` + dateArgs + `, {tz = "Local"})`:                    "unknown time zone",
		`ctx.time.parse(` + dateArgs + `, {tz = "Mars/Base"})`:                "unknown time zone",
	}
	for call, want := range cases {
		t.Run(call, func(t *testing.T) {
			assertError(t, sandbox.Run(t.Context(), call+" return {}", &fakeHost{}, sandbox.DefaultLimits).Err, want)
		})
	}
}
