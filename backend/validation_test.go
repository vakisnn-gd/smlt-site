package main

import "testing"

func TestNormalizeYouTubeID(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
		valid bool
	}{
		{name: "raw id", input: "dQw4w9WgXcQ", want: "dQw4w9WgXcQ", valid: true},
		{name: "watch url", input: "https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=42s", want: "dQw4w9WgXcQ", valid: true},
		{name: "short url", input: "https://youtu.be/dQw4w9WgXcQ?si=test", want: "dQw4w9WgXcQ", valid: true},
		{name: "shorts url", input: "youtube.com/shorts/dQw4w9WgXcQ", want: "dQw4w9WgXcQ", valid: true},
		{name: "embed url", input: "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", want: "dQw4w9WgXcQ", valid: true},
		{name: "other host", input: "https://example.com/watch?v=dQw4w9WgXcQ", valid: false},
		{name: "bad id", input: "dQw4w9WgXc", valid: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, valid := normalizeYouTubeID(tt.input)
			if got != tt.want || valid != tt.valid {
				t.Fatalf("normalizeYouTubeID(%q) = %q, %v; want %q, %v", tt.input, got, valid, tt.want, tt.valid)
			}
		})
	}
}

func TestParseEventIDRequiresExactIntegerPath(t *testing.T) {
	for _, tc := range []struct {
		path string
		want int
		ok   bool
	}{
		{path: "/api/events/42", want: 42, ok: true},
		{path: "/api/events/0", ok: false},
		{path: "/api/events/42extra", ok: false},
		{path: "/api/events/42/extra", ok: false},
		{path: "/api/events/-1", ok: false},
	} {
		got, ok := parseEventID(tc.path)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseEventID(%q) = %d, %v; want %d, %v", tc.path, got, ok, tc.want, tc.ok)
		}
	}
}
