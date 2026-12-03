package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/LuisPuertollano/AgentSemaphore/internal/aggregate"

	"github.com/LuisPuertollano/AgentSemaphore/internal/source"
	"github.com/LuisPuertollano/AgentSemaphore/internal/state"
	"github.com/LuisPuertollano/AgentSemaphore/internal/usage"
)

type panicky struct{}

func (panicky) ID() string          { return "claudeCode" }
func (panicky) Poll() source.Result { panic("boom") }

func TestPanickingSourceIsGreyNotACrash(t *testing.T) {
	v := poll([]source.Source{panicky{}}, "en")
	if v.State != state.Grey {
		t.Fatalf("state %v", v.State)
	}
}

func TestTruncate(t *testing.T) {
	long := strings.Repeat("a", 200)
	if got := truncate(long, 127); len([]rune(got)) != 127 || !strings.HasSuffix(got, "…") {
		t.Fatalf("len %d", len([]rune(got)))
	}
	if got := truncate("short", 127); got != "short" {
		t.Fatalf("%q", got)
	}
	if got := truncate(strings.Repeat("🔴", 100), 127); !strings.HasSuffix(got, "…") || len([]rune(got)) > 64 {
		t.Fatalf("surrogate pairs not counted: %d runes", len([]rune(got)))
	}
}

func TestASCIIJSONRoundTrips(t *testing.T) {
	in := map[string]string{"tooltip": "0 te esperan · 1 trabajando", "name": "Grüße 🔴 ñ"}
	data, _ := json.Marshal(in)
	out := asciiJSON(data)
	for _, c := range out {
		if c >= 0x80 {
			t.Fatalf("non-ASCII byte in %s", out)
		}
	}
	var back map[string]string
	if err := json.Unmarshal(out, &back); err != nil {
		t.Fatal(err)
	}
	if back["tooltip"] != in["tooltip"] || back["name"] != in["name"] {
		t.Fatalf("round trip changed text: %v", back)
	}
}

func TestMenuRowsShowEachSourceAndWhatIsNotVisible(t *testing.T) {
	v := aggregate.Build([]source.Result{
		{Source: "claudeCode", Sessions: []source.Session{{Name: "api", State: state.Red, Detail: "permission prompt"}}},
		{Source: "claudeDesktopToasts"},
	}, "en")
	got := strings.Join(texts(menuRows(v, "en", time.Now())), "\n")
	for _, want := range []string{
		"■ Claude Code sessions",
		"🔴  api  (permission prompt)",
		"■ Claude Desktop notifications (shows only what needs you)",
		"    nothing pending",
		"ⓘ Not visible:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("menu misses %q:\n%s", want, got)
		}
	}
}

func TestResendIcon(t *testing.T) {
	for tick := 1; tick <= 10; tick++ {
		if !resendIcon(tick) {
			t.Fatalf("tick %d: start-up ticks must re-send the icon", tick)
		}
	}
	if resendIcon(11) || resendIcon(29) {
		t.Fatal("after start-up, only every 30th tick re-sends")
	}
	if !resendIcon(30) || !resendIcon(60) {
		t.Fatal("every 30th tick re-sends")
	}
}

func TestReportURL(t *testing.T) {
	u := reportURL("v0.1.0-alpha.5")
	for _, want := range []string{"/issues/new?", "template=test-report.yml", "version=v0.1.0-alpha.5", "title=Test+report%3A+"} {
		if !strings.Contains(u, want) {
			t.Errorf("%s: missing %q", u, want)
		}
	}
}

func TestLeftClickOpensClaude(t *testing.T) {
	// macOS: the menu must stay reachable (systray sends every click to the left handler).
	if leftClickOpensClaude("darwin") {
		t.Error("darwin: a click must show the menu")
	}
	for _, g := range []string{"windows", "linux"} {
		if !leftClickOpensClaude(g) {
			t.Errorf("%s: left click should open Claude", g)
		}
	}
}

func TestMenuShowsHowLongRedsWaitAndGreensIdle(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	v := aggregate.Build([]source.Result{{Source: "claudeCode", Sessions: []source.Session{
		{Name: "new", State: state.Red, Detail: "permission prompt", Since: now.Add(-2 * time.Minute)},
		{Name: "old", State: state.Red, Detail: "input needed", Since: now.Add(-65 * time.Minute)},
		{Name: "nodate", State: state.Red},
		{Name: "busy", State: state.Orange, Since: now.Add(-time.Hour)},
		{Name: "done", State: state.Green, Since: now.Add(-20 * time.Second)},
		{Name: "future", State: state.Green, Since: now.Add(time.Hour)},
	}}}, "es")
	got := strings.Join(texts(menuRows(v, "es", now)), "\n")
	want := strings.Join([]string{
		"🔴  old  (input needed · 1 h 5 min)",
		"🔴  new  (permission prompt · 2 min)",
		"🔴  nodate",
		"🟠  busy",
		"🟢  done  (en reposo · <1 min)",
		"🟢  future",
	}, "\n")
	var rows []string
	for _, r := range strings.Split(got, "\n") {
		if strings.HasPrefix(r, "    ") && !strings.HasPrefix(strings.TrimSpace(r), "nada") {
			rows = append(rows, strings.TrimSpace(r))
		}
	}
	if strings.Join(rows, "\n") != want {
		t.Fatalf("menu:\n%s\nwant:\n%s", strings.Join(rows, "\n"), want)
	}
}

func TestSessionRowsOpenTheirFolderButNotGreyOnes(t *testing.T) {
	v := aggregate.Build([]source.Result{
		{Source: "claudeCode", Sessions: []source.Session{
			{Name: "api", State: state.Red, Open: source.Target{Dir: "/work/api"}},
			{Name: "broken", State: state.Grey, Open: source.Target{Dir: "/work/x"}},
		}},
		{Source: "claudeDesktopToasts"},
	}, "en")
	var clickable []string
	for _, r := range menuRows(v, "en", time.Now()) {
		if r.clickable() {
			clickable = append(clickable, strings.TrimSpace(r.Text))
		}
	}
	if len(clickable) != 1 || !strings.Contains(clickable[0], "api") {
		t.Fatalf("only the api row opens something: %q", clickable)
	}
}

func TestContextJoinsClaudeCodeSessionsOnly(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	cx, _ := usage.ParseContext([]byte(`{"session_id":"abc","context_window":{"used_percentage":81,"context_window_size":200000}}`), nil, now)
	if err := usage.SaveContext(dir, cx); err != nil {
		t.Fatal(err)
	}
	results := []source.Result{
		{Source: "claudeCode", Sessions: []source.Session{
			{Name: "api", State: state.Orange, SessionID: "abc"},
			{Name: "other", State: state.Green, SessionID: "zzz"},
		}},
		{Source: "agentHooks", Sessions: []source.Session{{Name: "Codex · x", State: state.Orange, SessionID: "abc"}}},
	}
	addContext(results, dir, "es", now)
	if s := results[0].Sessions[0]; s.Context != "81 % de la ventana de 200k" {
		t.Fatalf("joined by session id: %+v", s)
	}
	if results[0].Sessions[1].Context != "" || results[1].Sessions[0].Context != "" {
		t.Fatal("no figure for other sessions or other sources")
	}
	v := aggregate.Build(results, "es")
	got := strings.Join(texts(menuRows(v, "es", now)), "\n")
	if !strings.Contains(got, "api  (contexto 81 % de la ventana de 200k)") {
		t.Fatalf("menu:\n%s", got)
	}
	if v.State != state.Orange {
		t.Fatalf("the context never changes the dot: %v", v.State)
	}
}

func TestOneWaitingSessionIsNotCountedTwice(t *testing.T) {
	results := []source.Result{
		{Source: "claudeCode", Sessions: []source.Session{{Name: "Tests del agent semaphore", State: state.Red, Detail: "permission prompt"}}},
		{Source: "claudeDesktopToasts", Sessions: []source.Session{
			{Name: "scratch-2026-12-03-5b8b67 · Tests del agent semaphore", State: state.Red, Detail: "Claude Code (Desktop)"},
			{Name: "another chat", State: state.Red, Detail: "chat/Cowork"},
			{Name: "repo · Other session", State: state.Red, Detail: "Claude Code (Desktop)"},
		}},
	}
	dropDesktopEchoes(results)
	var names []string
	for _, s := range results[1].Sessions {
		names = append(names, s.Name)
	}
	if strings.Join(names, "|") != "another chat|repo · Other session" {
		t.Fatalf("kept %q", names)
	}
	if v := aggregate.Build(results, "es"); !strings.HasPrefix(v.Tooltip, "3 te esperan") {
		t.Fatalf("tooltip %q", v.Tooltip)
	}
	// Once the session no longer waits, its notification counts again (until it is seen).
	results = []source.Result{
		{Source: "claudeCode", Sessions: []source.Session{{Name: "Tests del agent semaphore", State: state.Green}}},
		{Source: "claudeDesktopToasts", Sessions: []source.Session{{Name: "x · Tests del agent semaphore", State: state.Red, Detail: "Claude Code (Desktop)"}}},
	}
	dropDesktopEchoes(results)
	if len(results[1].Sessions) != 1 {
		t.Fatal("kept while the session is not red")
	}
}

func TestRowsCarryTheirStateForMenuIcons(t *testing.T) {
	v := aggregate.Build([]source.Result{{Source: "claudeCode", Sessions: []source.Session{
		{Name: "api", State: state.Red, Detail: "permission prompt"},
	}}}, "en")
	rows := menuRows(v, "en", time.Now())
	var r menuRow
	for _, x := range rows {
		if x.HasDot {
			r = x
		}
	}
	if r.Dot != state.Red || r.Plain != "    api  (permission prompt)" || !strings.Contains(r.Text, "🔴  api") {
		t.Fatalf("%+v", r)
	}
	if rows[0].HasDot {
		t.Fatal("a group title has no dot")
	}
	// Windows shows 63 characters of a tray tooltip.
	long := truncate("AgentSemaphore: "+strings.Repeat("x", 100), tooltipLimitWindows)
	if n := len([]rune(long)); n != 63 || !strings.HasSuffix(long, "…") {
		t.Fatalf("%d %q", n, long)
	}
}
