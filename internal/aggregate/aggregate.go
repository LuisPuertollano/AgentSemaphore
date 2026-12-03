// Package aggregate combines the results of all sources into what the tray
// shows: one colour, a tooltip and the list of sessions. Worst state wins:
// red > grey > orange > green.
package aggregate

import (
	"sort"
	"strconv"
	"strings"

	"github.com/LuisPuertollano/AgentSemaphore/internal/i18n"
	"github.com/LuisPuertollano/AgentSemaphore/internal/source"
	"github.com/LuisPuertollano/AgentSemaphore/internal/state"
)

// View is everything the tray needs for one refresh.
type View struct {
	State    state.State
	Tooltip  string
	Sessions []source.Session // sorted: see less
	// Groups is the menu: one group per source, so it is clear what is watched.
	Groups []Group
	// NotVisible says what no source can see (shown at the end of the menu).
	NotVisible string
	// Usage: plan usage lines (title first), or none. Never changes State.
	Usage []string
}

// Group is one source in the menu.
type Group struct {
	Title    string           // translated source name
	Note     string           // e.g. "nothing pending", "not found on this system"
	Sessions []source.Session // worst state first
}

// hiddenWhenAbsent: sources that only matter once the user has set them up
// (no menu group while there is nothing to read).
var hiddenWhenAbsent = map[string]bool{"agentHooks": true}

// notes per source shown next to its title (only red is detected from notifications).
var titleNotes = map[string]string{"claudeDesktopToasts": "menu.toastsRedOnly"}

// dropZeros removes the "0 …" parts of the summary ("2 waiting · 0 working ·
// 1 idle" → "2 waiting · 1 idle"); every language starts each part with its
// number. At least one part stays.
func dropZeros(summary string) string {
	parts := strings.Split(summary, " · ")
	var kept []string
	for _, p := range parts {
		if !strings.HasPrefix(p, "0 ") {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		return summary
	}
	return strings.Join(kept, " · ")
}

// less orders sessions by urgency: worst state first; among reds, the one
// waiting longest first (a red with no known time after those with one);
// otherwise by name, so the menu does not jump around.
func less(a, b source.Session) bool {
	if a.State != b.State {
		return a.State > b.State
	}
	if a.State == state.Red && !a.Since.Equal(b.Since) {
		switch {
		case a.Since.IsZero():
			return false
		case b.Since.IsZero():
			return true
		}
		return a.Since.Before(b.Since)
	}
	return a.Name < b.Name
}

// Build turns source results into a View in the given language.
func Build(results []source.Result, lang string) View {
	var sessions []source.Session
	var blind []string
	for _, r := range results {
		sessions = append(sessions, r.Sessions...)
		if r.Health == source.Error {
			name := i18n.T(lang, "source."+r.Source)
			blind = append(blind, name)
			sessions = append(sessions, source.Session{Name: name, State: state.Grey, Detail: r.Detail})
		}
	}
	sort.SliceStable(sessions, func(i, j int) bool { return less(sessions[i], sessions[j]) })
	states := make([]state.State, len(sessions))
	count := map[state.State]int{}
	for i, s := range sessions {
		states[i] = s.State
		count[s.State]++
	}
	v := View{State: state.Worst(states...), Sessions: sessions, NotVisible: i18n.T(lang, "menu.notVisible")}
	for _, r := range results {
		if r.Health == source.Absent && hiddenWhenAbsent[r.Source] {
			continue
		}
		g := Group{Title: i18n.T(lang, "source."+r.Source)}
		if k, ok := titleNotes[r.Source]; ok {
			g.Title += " (" + i18n.T(lang, k) + ")"
		}
		switch r.Health {
		case source.Absent:
			g.Note = i18n.T(lang, "menu.sourceAbsent")
		case source.Error:
			g.Note = i18n.T(lang, "source.error", "source", i18n.T(lang, "source."+r.Source), "detail", r.Detail)
			g.Sessions = []source.Session{{Name: i18n.T(lang, "source."+r.Source), State: state.Grey, Detail: r.Detail}}
		default:
			g.Sessions = append([]source.Session(nil), r.Sessions...)
			sort.SliceStable(g.Sessions, func(i, j int) bool { return less(g.Sessions[i], g.Sessions[j]) })
			if len(g.Sessions) == 0 {
				g.Note = i18n.T(lang, "menu.sourceNothing")
			}
		}
		v.Groups = append(v.Groups, g)
	}

	var b strings.Builder
	if len(sessions) == 0 {
		b.WriteString(i18n.T(lang, "tooltip.allQuiet"))
	} else {
		b.WriteString(dropZeros(i18n.T(lang, "tooltip.summary",
			"waiting", strconv.Itoa(count[state.Red]),
			"working", strconv.Itoa(count[state.Orange]),
			"idle", strconv.Itoa(count[state.Green]))))
	}
	// What cannot be read comes before the names: Windows shows only the
	// first 63 characters of a tray tooltip.
	if len(blind) > 0 {
		b.WriteString("\n" + i18n.T(lang, "tooltip.unknown", "sources", strings.Join(blind, ", ")))
	}
	var waiting []string
	for _, s := range sessions {
		if s.State == state.Red {
			waiting = append(waiting, s.Name)
		}
	}
	if len(waiting) > 0 {
		b.WriteString("\n" + strings.Join(waiting, ", "))
	}
	v.Tooltip = b.String()
	return v
}
