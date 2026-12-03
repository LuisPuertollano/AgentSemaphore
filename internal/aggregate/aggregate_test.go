package aggregate

import (
	"strings"
	"testing"
	"time"

	"github.com/LuisPuertollano/AgentSemaphore/internal/source"
	"github.com/LuisPuertollano/AgentSemaphore/internal/state"
)

func TestEmptyIsGreen(t *testing.T) {
	v := Build(nil, "en")
	if v.State != state.Green || !strings.Contains(v.Tooltip, "All quiet") {
		t.Fatalf("%+v", v)
	}
}

func TestWorstWinsAndOrder(t *testing.T) {
	v := Build([]source.Result{{Source: "claudeCode", Sessions: []source.Session{
		{Name: "b", State: state.Green}, {Name: "a", State: state.Orange}, {Name: "z", State: state.Red},
	}}}, "en")
	if v.State != state.Red {
		t.Fatalf("state %v", v.State)
	}
	if v.Sessions[0].Name != "z" || v.Sessions[1].Name != "a" || v.Sessions[2].Name != "b" {
		t.Fatalf("order %+v", v.Sessions)
	}
	if !strings.HasPrefix(v.Tooltip, "1 waiting · 1 working · 1 idle\nz") {
		t.Fatalf("tooltip %q", v.Tooltip)
	}
}

func TestBrokenSourceIsGreyAndBeatsOrange(t *testing.T) {
	v := Build([]source.Result{
		{Source: "claudeCode", Sessions: []source.Session{{Name: "a", State: state.Orange}}},
		{Source: "claudeDesktopToasts", Health: source.Error, Detail: "no such table"},
	}, "es")
	if v.State != state.Grey {
		t.Fatalf("state %v", v.State)
	}
	if !strings.Contains(v.Tooltip, "No se puede leer: Avisos de Claude Desktop") {
		t.Fatalf("tooltip %q", v.Tooltip)
	}
}

func TestAbsentSourceIsNotAnError(t *testing.T) {
	v := Build([]source.Result{{Source: "claudeCode", Health: source.Absent}}, "en")
	if v.State != state.Green {
		t.Fatalf("absent source must not turn grey: %v", v.State)
	}
}

func TestGroupsSayWhatIsWatched(t *testing.T) {
	v := Build([]source.Result{
		{Source: "claudeCode", Sessions: []source.Session{{Name: "b", State: state.Green}, {Name: "a", State: state.Red}}},
		{Source: "claudeDesktopToasts", Health: source.Absent},
	}, "en")
	if len(v.Groups) != 2 {
		t.Fatalf("groups %+v", v.Groups)
	}
	if v.Groups[0].Title != "Claude Code sessions" || v.Groups[0].Sessions[0].Name != "a" || v.Groups[0].Note != "" {
		t.Errorf("claude code group %+v", v.Groups[0])
	}
	if v.Groups[1].Title != "Claude Desktop notifications (shows only what needs you)" || v.Groups[1].Note != "not found on this system" {
		t.Errorf("toasts group %+v", v.Groups[1])
	}
	if !strings.HasPrefix(v.NotVisible, "Not visible:") {
		t.Errorf("not-visible line %q", v.NotVisible)
	}
	empty := Build([]source.Result{{Source: "claudeCode"}}, "es")
	if empty.Groups[0].Note != "nada pendiente" {
		t.Errorf("empty source note %q", empty.Groups[0].Note)
	}
	broken := Build([]source.Result{{Source: "claudeDesktopToasts", Health: source.Error, Detail: "no such table"}}, "en")
	if g := broken.Groups[0]; len(g.Sessions) != 1 || g.Sessions[0].State != state.Grey || !strings.Contains(g.Note, "no such table") {
		t.Errorf("broken source group %+v", g)
	}
}

func TestHooksGroupHiddenUntilInstalled(t *testing.T) {
	absent := []source.Result{{Source: "claudeCode", Health: source.OK}, {Source: "agentHooks", Health: source.Absent}}
	for _, g := range Build(absent, "en").Groups {
		if strings.Contains(g.Title, "Other agents") {
			t.Fatal("no hooks installed: no 'Other agents' group")
		}
	}
	present := []source.Result{{Source: "agentHooks", Health: source.OK}}
	if g := Build(present, "en").Groups; len(g) != 1 || !strings.Contains(g[0].Title, "Other agents") {
		t.Fatalf("hooks installed: group expected, got %+v", g)
	}
}

func TestRedsWaitingLongestComeFirst(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	v := Build([]source.Result{
		{Source: "claudeCode", Sessions: []source.Session{
			{Name: "a", State: state.Red, Since: t0.Add(5 * time.Minute)},
			{Name: "b", State: state.Red},
			{Name: "c", State: state.Green, Since: t0},
			{Name: "d", State: state.Red, Since: t0},
		}},
		{Source: "claudeDesktopToasts", Sessions: []source.Session{{Name: "chat", State: state.Red, Since: t0.Add(time.Minute)}}},
	}, "en")
	var got []string
	for _, s := range v.Sessions {
		got = append(got, s.Name)
	}
	if strings.Join(got, ",") != "d,chat,a,b,c" {
		t.Fatalf("order %v", got)
	}
	if !strings.HasSuffix(v.Tooltip, "\nd, chat, a, b") {
		t.Fatalf("tooltip lists the longest wait first: %q", v.Tooltip)
	}
	if g := v.Groups[0].Sessions; g[0].Name != "d" || g[1].Name != "a" || g[2].Name != "b" {
		t.Fatalf("group order %+v", g)
	}
}

func TestTooltipLeavesOutZeroCountsInEveryLanguage(t *testing.T) {
	for _, lang := range []string{"en", "es", "de", "fr", "it", "zh", "hi"} {
		v := Build([]source.Result{{Source: "claudeCode", Sessions: []source.Session{
			{Name: "a", State: state.Red}, {Name: "b", State: state.Green},
		}}}, lang)
		first := strings.SplitN(v.Tooltip, "\n", 2)[0]
		if strings.Contains(first, "0 ") || strings.Count(first, " · ") != 1 {
			t.Errorf("%s: %q", lang, first)
		}
	}
	// A source that cannot be read comes before the names (Windows shows 63 characters).
	v := Build([]source.Result{
		{Source: "claudeCode", Sessions: []source.Session{{Name: "a-very-long-session-name", State: state.Red}}},
		{Source: "agentHooks", Health: source.Error, Detail: "x"},
	}, "en")
	lines := strings.Split(v.Tooltip, "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[1], "Cannot read") || lines[2] != "a-very-long-session-name" {
		t.Fatalf("%q", v.Tooltip)
	}
}
