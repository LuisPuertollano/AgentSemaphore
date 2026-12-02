package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestContextAgainstTheChosenAutoCompactWindow(t *testing.T) {
	home := t.TempDir()
	settings := filepath.Join(home, "settings.json")
	os.WriteFile(settings, []byte(`{"autoCompactWindow": 500000, "modelSettings": {"claude-opus-5-5": {"autoCompactWindow": 400000}, "claude-x": {"effortLevel": "high"}}}`), 0o644)
	in := func(model string, pct float64) []byte {
		return []byte(`{"session_id":"s1","model":{"id":"` + model + `"},"context_window":{"used_percentage":` +
			itoa(int64(pct)) + `,"context_window_size":1000000}}`)
	}
	for _, c := range []struct {
		name, env, model string
		pct              float64
		want             string
	}{
		{"per-model window, as follow-up measures it", "", "claude-opus-5-5", 20, "50 % of 400k"},
		{"top-level window when the model has none", "", "claude-x", 20, "40 % of 500k"},
		{"the environment variable wins", "200k", "claude-opus-5-5", 10, "50 % of 200k"},
		{"a window as large as the context: the window", "1M", "claude-opus-5-5", 37, "37 % of the 1M window"},
	} {
		got, ok := ParseContext(in(c.model, c.pct), ChosenFrom(c.env, settings), now)
		if !ok || got.Label("of {n}", "of the {n} window") != c.want {
			t.Errorf("%s: %q %+v", c.name, got.Label("of {n}", "of the {n} window"), got)
		}
	}
	// No choice ("auto"): Claude Code decides the size and does not report it, so the full window.
	got, _ := ParseContext(in("claude-opus-5-5", 37), ChosenFrom("", filepath.Join(home, "missing.json")), now)
	if got.Label("of {n}", "of the {n} window") != "37 % of the 1M window" {
		t.Errorf("auto: %+v", got)
	}
	// No window size: the percentage as reported.
	got, _ = ParseContext([]byte(`{"session_id":"s1","context_window":{"used_percentage":12}}`), nil, now)
	if got.Label("of {n}", "of the {n} window") != "12 %" {
		t.Errorf("no size: %+v", got)
	}
}

func TestWindowEnv(t *testing.T) {
	for v, want := range map[string]int{"": 0, "200000": 200000, "200k": 200000, "1M": 1000000, "200": 100000, "5M": 1000000, "abc": 0, "-1": 0} {
		if got := parseWindowEnv(v); got != want {
			t.Errorf("%q: %d, want %d", v, got, want)
		}
	}
}

func TestContextPerSession(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{
		`{"session_id":"s1","context_window":{"used_percentage":null}}`,
		`{"context_window":{"used_percentage":40}}`,
		`{"session_id":"s1","context_window":{"used_percentage":"40"}}`,
	} {
		if _, ok := ParseContext([]byte(bad), nil, now); ok {
			t.Errorf("nothing from %s", bad)
		}
	}
	c, ok := ParseContext([]byte(`{"session_id":"s1","transcript_path":"/x","context_window":{"used_percentage":42.6,"context_window_size":200000}}`), nil, now)
	if !ok || c.Percent != 42.6 || c.Limit != 200000 {
		t.Fatalf("parse: %+v %v", c, ok)
	}
	if err := SaveContext(dir, c); err != nil {
		t.Fatal(err)
	}
	if got, ok := ContextOf(dir, "s1", now.Add(time.Hour)); !ok || got.Percent != 42.6 {
		t.Fatalf("read back: %+v %v", got, ok)
	}
	if _, ok := ContextOf(dir, "s2", now); ok {
		t.Fatal("another session has no figure")
	}
	if _, ok := ContextOf(dir, "s1", now.Add(25*time.Hour)); ok {
		t.Fatal("a day-old figure is dropped")
	}
	b, _ := os.ReadFile(contextFile(dir, "s1"))
	if len(b) == 0 || len(b) > 200 {
		t.Fatalf("only the id, the numbers and the time are kept: %s", b)
	}
	old := contextFile(dir, "old")
	os.WriteFile(old, []byte(`{}`), 0o644)
	os.Chtimes(old, now.Add(-48*time.Hour), now.Add(-48*time.Hour))
	c.Session = "s3"
	SaveContext(dir, c)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("stale file not pruned")
	}
}
