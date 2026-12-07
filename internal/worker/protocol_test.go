package worker

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/eternasuno/moon-feed/internal/model"
	"github.com/eternasuno/moon-feed/internal/rss"
	"github.com/eternasuno/moon-feed/internal/sandbox"
	"github.com/eternasuno/moon-feed/internal/settings"
)

const testFrameLimit = 4096

func TestFrameStartRoundTrip(t *testing.T) {
	want := frame{Kind: kindStart, Start: Start{
		Code:              "return {}",
		Limits:            sandbox.Limits{Memory: 16 << 20, LogLines: 50, LogBytes: 4096},
		HasDeadline:       true,
		DeadlineUnixMilli: 1_800_000_000_000,
		Feeds:             []model.Feed{{ID: "feed-1", Name: "News", URL: "https://example.test/feed", MaxItems: 15}},
		Settings:          settings.Settings{Concurrency: 2, DefaultMaxItems: 10, UserAgent: "Moonfeed test"},
		AllowPrivate:      true,
		SelfURL:           "https://example.test/rss/feed.xml",
		WantFeed:          true,
	}}
	assertFrameEqual(t, roundTripFrame(t, want), want)
}

func TestFrameRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		want frame
	}{
		{"cache put with invalid UTF-8", frame{Kind: kindCall, Call: call{
			Method: methodCachePut, Key: "key\xff\xfe", Data: []byte("data\xfe\xff"),
		}}},
		{"LLM call", frame{Kind: kindCall, Call: call{
			Method: methodLLM, LLM: model.LLMRequest{Prompt: "Summarize this", System: "Use one sentence", JSON: true},
		}}},
		{"cache miss", frame{Kind: kindReply}},
		{"log", frame{Kind: kindLog, Log: "script started"}},
		{"done with feed", frame{Kind: kindDone, Done: done{
			XMLBytes: 1 << 32, ItemCount: 1, BuiltUnixMilli: 123, HasFeed: true,
			Feed: rss.Channel{Title: "News", Link: "https://example.test/", Description: "Updates", Items: []rss.Item{
				{GUID: "item-1", Title: "Headline", Link: "https://example.test/item", Description: "Summary", PubDate: 0},
			}},
		}}},
		{"done with error", frame{Kind: kindDone, Done: done{Failed: true, Err: "script failed"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertFrameEqual(t, roundTripFrame(t, tc.want), tc.want)
		})
	}
}

func TestFrameEmptyCacheHit(t *testing.T) {
	want := frame{Kind: kindReply, Reply: reply{Found: true, Data: []byte{}}}
	got := roundTripFrame(t, want)

	// Gob decodes an empty byte slice as nil, so compare lengths.
	if len(got.Reply.Data) != 0 {
		t.Fatalf("reply data length = %d, want 0", len(got.Reply.Data))
	}

	got.Reply.Data = want.Reply.Data
	assertFrameEqual(t, got, want)
}

func TestFrameStream(t *testing.T) {
	frames := []frame{
		{Kind: kindLog, Log: "first"},
		{Kind: kindLog, Log: "second"},
		{Kind: kindDone, Done: done{Failed: true, Err: "script failed"}},
	}
	var stream bytes.Buffer
	for _, want := range frames {
		if err := writeFrame(&stream, &want, testFrameLimit); err != nil {
			t.Fatal(err)
		}
	}

	for _, want := range frames {
		got, err := readFrame(&stream, testFrameLimit)
		if err != nil {
			t.Fatal(err)
		}

		assertFrameEqual(t, got, want)
	}

	_, err := readFrame(&stream, testFrameLimit)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("read after final frame: got %v, want io.EOF", err)
	}

	exactEOF := err == io.EOF //nolint:errorlint // The wire reader promises the unwrapped sentinel.
	if !exactEOF {
		t.Fatalf("read after final frame: got %v, want exact io.EOF", err)
	}
}

func TestReadFrameErrors(t *testing.T) {
	cases := []struct {
		name string
		wire []byte
		want error
	}{
		{"truncated header", []byte{0, 0}, io.ErrUnexpectedEOF},
		{"truncated body", []byte{0, 0, 0, 2, 0}, io.ErrUnexpectedEOF},
		{"oversize header", binary.BigEndian.AppendUint32(nil, testFrameLimit+1), errFrameTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := readFrame(bytes.NewReader(tc.wire), testFrameLimit)
			if !errors.Is(err, tc.want) {
				t.Fatalf("readFrame error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestReadFrameGarbageBody(t *testing.T) {
	_, err := readFrame(bytes.NewReader([]byte{0, 0, 0, 1, 0xff}), testFrameLimit)
	if err == nil || !strings.HasPrefix(err.Error(), "decode worker frame: ") {
		t.Fatalf("readFrame error = %v, want a decode error", err)
	}
}

func TestWriteFrameOversize(t *testing.T) {
	var stream bytes.Buffer
	f := frame{Kind: kindLog, Log: strings.Repeat("x", testFrameLimit+1)}
	if err := writeFrame(&stream, &f, testFrameLimit); !errors.Is(err, errFrameTooLarge) {
		t.Fatalf("writeFrame error = %v, want %v", err, errFrameTooLarge)
	}

	if stream.Len() != 0 {
		t.Fatalf("writeFrame wrote %d bytes, want 0", stream.Len())
	}
}

func TestFrameLimit(t *testing.T) {
	for _, tc := range []struct{ memory, want uint64 }{
		{1 << 20, 4<<20 + 32<<20},
		{1 << 30, math.MaxUint32},
		{math.MaxUint64, math.MaxUint32},
	} {
		if got := frameLimit(sandbox.Limits{Memory: tc.memory}); got != tc.want {
			t.Errorf("frameLimit(%d) = %d, want %d", tc.memory, got, tc.want)
		}
	}
}

func TestTrailerLimit(t *testing.T) {
	for _, tc := range []struct{ memory, want uint64 }{
		{1 << 20, 4<<20 + 32<<20},
		{1 << 30, 4<<30 + 32<<20},
		{math.MaxUint64, math.MaxUint64},
	} {
		if got := trailerLimit(sandbox.Limits{Memory: tc.memory}); got != tc.want {
			t.Errorf("trailerLimit(%d) = %d, want %d", tc.memory, got, tc.want)
		}
	}
}

func roundTripFrame(t *testing.T, input frame) frame {
	t.Helper()

	var stream bytes.Buffer
	if err := writeFrame(&stream, &input, testFrameLimit); err != nil {
		t.Fatal(err)
	}

	got, err := readFrame(&stream, testFrameLimit)
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func assertFrameEqual(t *testing.T, got, want frame) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded frame = %#v, want %#v", got, want)
	}
}
