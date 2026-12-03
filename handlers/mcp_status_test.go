package handlers

import (
	"strings"
	"testing"
)

func TestParseMemoryLimit(t *testing.T) {
	cases := map[string]int64{
		"14.9 GiB": 15998753177,
		"16.0 GB":  16000000000,
		"512 MiB":  512 << 20,
		"":         0,
		"bogus":    0,
	}
	for in, want := range cases {
		if got := parseMemoryLimit(in); got != want {
			t.Errorf("parseMemoryLimit(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestMemoryAssessment(t *testing.T) {
	limit := int64(15 << 30)
	full := memoryAssessment(limit, 4<<20, 0, limit)
	if !strings.Contains(full, "Memory does not explain a timeout") {
		t.Errorf("a full cache with no working memory must say memory is not the cause: %s", full)
	}
	if s := memoryAssessment(1<<30, 13<<30, 0, limit); !strings.Contains(s, "Working memory is high") {
		t.Errorf("high working memory not flagged: %s", s)
	}
	if s := memoryAssessment(1<<30, 1<<30, 2<<30, limit); !strings.Contains(s, "spilled to disk") {
		t.Errorf("spill not flagged: %s", s)
	}
}
