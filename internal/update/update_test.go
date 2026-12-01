package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		tag, cur string
		want     bool
	}{
		{"v0.1.0-alpha.8", "v0.1.0-alpha.7", true},
		{"v0.1.0-alpha.10", "v0.1.0-alpha.9", true}, // numeric, not text
		{"v0.1.0-alpha.7", "v0.1.0-alpha.7", false},
		{"v0.1.0", "v0.1.0-alpha.7", true}, // a release beats its pre-releases
		{"v0.1.0-beta.1", "v0.1.0-alpha.9", true},
		{"v0.1.0-alpha.7", "v0.1.0", false},
		{"v0.2.0", "v0.1.9", true},
		{"v1.0.0", "dev", false}, // a local build never hears about releases
		{"nonsense", "v0.1.0", false},
	} {
		if got := Newer(c.tag, c.cur); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.tag, c.cur, got)
		}
	}
}

const page = "https://github.com/LuisPuertollano/AgentSemaphore/releases/tag/"

func TestNewestSkipsDraftsAndForeignLinks(t *testing.T) {
	body := []byte(`[
	 {"tag_name":"v0.1.0-alpha.9","html_url":"` + page + `v0.1.0-alpha.9","draft":true,"prerelease":true},
	 {"tag_name":"v0.1.0-alpha.12","html_url":"https://example.com/evil","prerelease":true},
	 {"tag_name":"v0.1.0-alpha.8","html_url":"` + page + `v0.1.0-alpha.8","prerelease":true},
	 {"tag_name":"v0.0.9","html_url":"` + page + `v0.0.9"}
	]`)
	r, err := Newest(body, "v0.1.0-alpha.7")
	if err != nil || r.Tag != "v0.1.0-alpha.8" {
		t.Fatalf("pre-release user: %+v %v", r, err)
	}
	// Someone on a full release is not told about pre-releases.
	if r, _ := Newest(body, "v0.0.9"); r.Tag != "v0.0.9" {
		t.Fatalf("release user: %+v", r)
	}
	if _, err := Newest([]byte(`{"message":"rate limited"}`), "v0.1.0"); err == nil {
		t.Error("an answer that is not a list is an error")
	}
}

func TestCheckOnceADayAndOnlyCache(t *testing.T) {
	var calls atomic.Int32
	answer := `[{"tag_name":"v0.1.0-alpha.8","html_url":"` + page + `v0.1.0-alpha.8","prerelease":true}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("nothing about the user is sent")
		}
		w.Write([]byte(answer))
	}))
	defer srv.Close()
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	c := New(t.TempDir(), "v0.1.0-alpha.7")
	c.URL, c.Now = srv.URL, func() time.Time { return now }

	if _, ok := c.Available(); ok || !c.Due() {
		t.Fatal("nothing known yet, a check is due")
	}
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r, ok := c.Available(); !ok || r.Tag != "v0.1.0-alpha.8" || r.URL != page+"v0.1.0-alpha.8" {
		t.Fatalf("available: %+v %v", r, ok)
	}
	now = now.Add(23 * time.Hour)
	if c.Due() {
		t.Fatal("not again within a day")
	}
	now = now.Add(time.Hour)
	if !c.Due() {
		t.Fatal("due after a day")
	}
	// After updating, the cached release is no longer newer.
	c.Current = "v0.1.0-alpha.8"
	if _, ok := c.Available(); ok {
		t.Fatal("already on the newest")
	}
	// A failed check still counts as a check (no retry on every tick).
	srv.Close()
	if err := c.Check(context.Background()); err == nil {
		t.Fatal("server gone: error")
	}
	if c.Due() {
		t.Fatal("a failure waits for the next day too")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls %d", calls.Load())
	}
	// A local build does not ask at all.
	d := New(t.TempDir(), "dev")
	d.URL = "http://127.0.0.1:1"
	if err := d.Check(context.Background()); err == nil {
		t.Fatal("dev build: no check")
	}
}
