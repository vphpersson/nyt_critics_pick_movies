package main

import (
	"bytes"
	"encoding/json/v2"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/vphpersson/nyt_critics_pick_movies/pkg/types"
)

func TestToPicks(t *testing.T) {
	t.Parallel()

	const (
		older = "https://www.nytimes.com/2026/11/12/movies/older.html"
		newer = "https://www.nytimes.com/2026/11/19/movies/newer.html"
	)
	testCases := []struct {
		name    string
		entries []*types.Entry
		want    []*filmsPick
	}{
		{
			name: "a review is its link and day, the film's title and directors, and its summary",
			entries: []*types.Entry{{
				Title: "Earlier", Directors: []string{"A Director"}, ReviewPublishDate: "2026-11-12T10:00:05.000Z", ReviewLeadParagraph: "Older summary.",
				ReviewLink: older,
			}},
			want: []*filmsPick{{Url: older, Published: "2026-11-12", Title: "Earlier", Directors: []string{"A Director"}, Summary: "Older summary."}},
		},
		{
			name:    "an IMDb id the review gives",
			entries: []*types.Entry{{Title: "Newer", IMDBID: new("tt0133093"), ReviewPublishDate: "2026-11-19T09:00:00.000Z", ReviewLink: newer}},
			want:    []*filmsPick{{Url: newer, Published: "2026-11-19", Title: "Newer", ImdbId: "tt0133093"}},
		},
		{name: "no entry", entries: []*types.Entry{nil}},
		{name: "no link", entries: []*types.Entry{{Title: "No link", ReviewPublishDate: "2026-11-20T10:00:00.000Z"}}},
		{name: "a date shorter than a day", entries: []*types.Entry{{Title: "No day", ReviewLink: "https://www.nytimes.com/x.html", ReviewPublishDate: "2026"}}},
		{
			name: "the newest first",
			entries: []*types.Entry{
				{Title: "Earlier", ReviewPublishDate: "2026-11-12T10:00:05.000Z", ReviewLink: older},
				{Title: "Newer", ReviewPublishDate: "2026-11-19T09:00:00.000Z", ReviewLink: newer},
			},
			want: []*filmsPick{{Url: newer, Published: "2026-11-19", Title: "Newer"}, {Url: older, Published: "2026-11-12", Title: "Earlier"}},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := toPicks(testCase.entries); !reflect.DeepEqual(got, testCase.want) {
				gotJson, _ := json.Marshal(got)
				wantJson, _ := json.Marshal(testCase.want)
				t.Errorf("picks %s, want %s", gotJson, wantJson)
			}
		})
	}
}

// TestLogFatesShapes holds the fates' lines to the shapes Elasticsearch's mapping has for their fields, as the real
// logger writes them: a line whose url is a string, where ECS has an object, is refused whole, and a count named
// deferred lands on another job's boolean.
//
//nolint:paralleltest // The lines are written through slog's default logger, which the test sets.
func TestLogFatesShapes(t *testing.T) {
	const address = "https://www.nytimes.com/2026/11/19/movies/a-film.html"

	testCases := []struct {
		name    string
		fate    *pickFate
		message string
		path    []string
		want    any
	}{
		{name: "a pick added, its url an object", fate: &pickFate{Url: address, Outcome: "added", Film: "f1", Title: "A Film", Year: 2026, By: "imdb"},
			message: "A pick was added.", path: []string{"url", "full"}, want: address},
		{name: "a pick unmatched, its url an object", fate: &pickFate{Url: address, Outcome: "unmatched", Reason: "no film"},
			message: "A pick was unmatched; left out.", path: []string{"url", "full"}, want: address},
		{name: "a pick invalid, its url an object", fate: &pickFate{Url: address, Outcome: "invalid", Reason: "no title"},
			message: "A pick was invalid; left out.", path: []string{"url", "full"}, want: address},
		{name: "the picks deferred, counted under a name of their own", fate: &pickFate{Url: address, Outcome: "deferred"},
			message: "Fed the picks.", path: []string{"deferred_picks"}, want: float64(1)},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var buffer bytes.Buffer
			previous := slog.Default()
			slog.SetDefault(newLogger(&buffer).Logger)
			t.Cleanup(func() { slog.SetDefault(previous) })

			logFates(t.Context(), []*pickFate{testCase.fate})

			var line map[string]any
			for text := range strings.SplitSeq(strings.TrimSpace(buffer.String()), "\n") {
				var fields map[string]any
				if err := json.Unmarshal([]byte(text), &fields); err != nil {
					t.Fatalf("json unmarshal %q: %v", text, err)
				}
				if fields["msg"] == testCase.message {
					line = fields
				}
			}
			if line == nil {
				t.Fatalf("no line %q in %q", testCase.message, buffer.String())
			}
			var got any = line
			for _, key := range testCase.path {
				object, ok := got.(map[string]any)
				if !ok {
					t.Fatalf("%v is no object, in %v", got, line)
				}
				got = object[key]
			}
			if got != testCase.want {
				t.Errorf("%s = %v, want %v, in %v", strings.Join(testCase.path, "."), got, testCase.want, line)
			}
		})
	}
}
