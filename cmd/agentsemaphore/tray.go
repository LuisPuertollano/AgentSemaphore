package main

import (
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/systray"

	"github.com/LuisPuertollano/AgentSemaphore/internal/aggregate"
	"github.com/LuisPuertollano/AgentSemaphore/internal/autostart"
	"github.com/LuisPuertollano/AgentSemaphore/internal/config"
	"github.com/LuisPuertollano/AgentSemaphore/internal/desktop"
	"github.com/LuisPuertollano/AgentSemaphore/internal/i18n"
	"github.com/LuisPuertollano/AgentSemaphore/internal/icon"
	"github.com/LuisPuertollano/AgentSemaphore/internal/source"
	"github.com/LuisPuertollano/AgentSemaphore/internal/state"
	"github.com/LuisPuertollano/AgentSemaphore/internal/usage"
)

// maxMenuRows is how many lines the status part of the menu can show
// (group titles, sessions, notes); the rest are summarised as "+N".
const maxMenuRows = 24

// menuRow is one status line of the menu; a click opens Open, if set.
type menuRow struct {
	Text string
	Open source.Target
	// Session rows: their state, and the text without the coloured emoji,
	// for menus that draw the dot as an icon instead (Windows).
	Dot    state.State
	HasDot bool
	Plain  string
}

// menuIcons: Windows draws menu text with GDI, which shows the coloured dot
// emoji in grey (seen on Windows 11 ARM64 with alpha.8: red, orange and green
// rows looked the same), so there the dot is a real icon on each row.
var menuIcons = runtime.GOOS == "windows"

func texts(rows []menuRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Text
	}
	return out
}

// clickable: the row opens something that can be opened on this system.
func (r menuRow) clickable() bool {
	return r.Open.Dir != "" || r.Open.Claude && desktop.CanOpenClaude() || r.Open.Pid > 0 && desktop.CanFocus()
}

// menuRows turns the view into the status lines of the menu: one block per
// source (title, then its sessions or a note), and finally what no source sees.
// Reds show how long they have waited and greens how long they have been idle,
// when the source knows.
func menuRows(v aggregate.View, lang string, now time.Time) []menuRow {
	var rows []menuRow
	add := func(s string) { rows = append(rows, menuRow{Text: s}) }
	for _, g := range v.Groups {
		add("■ " + g.Title)
		for _, s := range g.Sessions {
			label := fmt.Sprintf("    %s  %s", dots[s.State], s.Name)
			plain := "    " + s.Name
			var info []string
			if s.Detail != "" && (s.State == state.Red || s.State == state.Grey) {
				info = append(info, s.Detail)
			}
			if d, ok := elapsed(s.Since, now); ok {
				switch s.State {
				case state.Red:
					info = append(info, d)
				case state.Green:
					info = append(info, i18n.T(lang, "menu.idle"), d)
				}
			}
			if s.Context != "" && s.State != state.Grey {
				info = append(info, i18n.T(lang, "menu.context", "fill", s.Context))
			}
			if len(info) > 0 {
				label += "  (" + strings.Join(info, " · ") + ")"
				plain += "  (" + strings.Join(info, " · ") + ")"
			}
			r := menuRow{Text: label, Dot: s.State, HasDot: true, Plain: plain}
			if s.State != state.Grey {
				r.Open = s.Open
			}
			rows = append(rows, r)
		}
		if g.Note != "" && len(g.Sessions) == 0 {
			add("    " + g.Note)
		}
	}
	if len(v.Usage) > 0 {
		add("■ " + v.Usage[0])
		for _, u := range v.Usage[1:] {
			add(u)
		}
	}
	if v.NotVisible != "" {
		add("ⓘ " + v.NotVisible)
	}
	return rows
}

// elapsed formats how long ago since was ("<1 min", "6 min", "2 h 5 min",
// "3 d"). Unknown or future times (a clock mismatch) show nothing.
func elapsed(since, now time.Time) (string, bool) {
	if since.IsZero() || since.After(now.Add(time.Minute)) {
		return "", false
	}
	d := now.Sub(since)
	if d < time.Minute {
		return "<1 min", true
	}
	return usage.Until(d.Truncate(time.Minute)), true
}

// focus brings the session's own window to the front and logs how it was
// found, so a wrong window can be traced from the log.
func (cfg *trayConfig) focus(t source.Target) bool {
	hints := []string{t.Name}
	if t.Dir != "" {
		hints = append(hints, filepath.Base(t.Dir))
	}
	ok, how := desktop.FocusSession(t.Pid, hints...)
	cfg.log.Printf("focus pid %d: %s (ok=%v)", t.Pid, how, ok)
	return ok
}

// open does what a click on a session row asks for.
func (cfg *trayConfig) open(t source.Target) {
	var err error
	switch {
	case t.Claude:
		err = desktop.OpenClaude()
	case t.Pid > 0 && cfg.focus(t):
		return // its terminal or editor window is in front now
	case t.Dir != "":
		editor := cfg.settings.Editor
		if editor == "" {
			editor = t.Editor
		}
		err = desktop.OpenFolder(t.Dir, editor) // the file manager if the editor is not installed
	}
	if err != nil {
		cfg.log.Printf("open: %v", err)
	}
}

// setRowIcon gives a row its dot icon (or a blank one) when that changes and
// returns the title to show next to it.
func setRowIcon(it *systray.MenuItem, current *int, r menuRow) string {
	want := 1 // blank
	if r.HasDot {
		want = 2 + int(r.Dot)
	}
	if *current != want {
		if r.HasDot {
			it.SetIcon(iconBytes(r.Dot))
		} else {
			it.SetIcon(icon.ICO(icon.Blank()))
		}
		*current = want
	}
	if r.HasDot {
		return r.Plain
	}
	return r.Text
}

type trayConfig struct {
	sources      []source.Source
	lang         string
	interval     time.Duration
	log          *log.Logger
	settings     config.Settings
	settingsPath string
}

// settingsMu guards cfg.settings: several menu switches change and save it.
var settingsMu sync.Mutex

// saveSetting changes one setting and saves the file.
func (cfg *trayConfig) saveSetting(change func(*config.Settings)) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	change(&cfg.settings)
	if err := config.Save(cfg.settingsPath, cfg.settings); err != nil {
		cfg.log.Printf("save settings: %v", err)
	}
}

var dots = map[state.State]string{state.Red: "🔴", state.Orange: "🟠", state.Green: "🟢", state.Grey: "⚪"}

func runTray(cfg trayConfig) {
	systray.Run(func() { onReady(cfg) }, func() { cfg.log.Println("exit") })
}

// resendIcon reports whether refresh number tick re-sends an unchanged icon:
// every tick for the first 10, then every 30th.
func resendIcon(tick int) bool { return tick <= 10 || tick%30 == 0 }

func iconBytes(s state.State) []byte {
	p := icon.PNG(s)
	if runtime.GOOS == "windows" {
		return icon.ICO(p)
	}
	return p
}

func onReady(cfg trayConfig) {
	T := func(key string, args ...string) string { return i18n.T(cfg.lang, key, args...) }
	systray.SetIcon(iconBytes(state.Grey))
	systray.SetTooltip("AgentSemaphore: " + T("tooltip.starting"))

	items := make([]*systray.MenuItem, maxMenuRows)
	rowIcons := make([]int, maxMenuRows) // what each row's icon shows now (Windows): 0 none yet
	var shown atomic.Value               // []menuRow currently in the menu
	for i := range items {
		items[i] = systray.AddMenuItem("", "")
		items[i].Disable()
		items[i].Hide()
		go func(i int, it *systray.MenuItem) {
			for range it.ClickedCh {
				rows, _ := shown.Load().([]menuRow)
				if i < len(rows) && rows[i].clickable() {
					cfg.open(rows[i].Open)
				}
			}
		}(i, items[i])
	}
	more := systray.AddMenuItem("", "")
	more.Disable()
	more.Hide()
	systray.AddSeparator()

	openClaude := func() {
		if err := desktop.OpenClaude(); err != nil {
			cfg.log.Printf("open Claude: %v", err)
		}
	}
	if desktop.CanOpenClaude() {
		open := systray.AddMenuItem(T("menu.openClaude"), "")
		go func() {
			for range open.ClickedCh {
				openClaude()
			}
		}()
		if leftClickOpensClaude(runtime.GOOS) {
			systray.SetOnTapped(openClaude) // left click opens Claude, right click shows the menu
		}
	}
	var flashOn atomic.Bool // read by the refresh loop, written by the menu
	flashOn.Store(cfg.settings.FlashOnRed)
	if desktop.CanFlash() {
		flash := systray.AddMenuItemCheckbox(T("menu.flashOnRed"), "", flashOn.Load())
		go func() {
			for range flash.ClickedCh {
				on := !flashOn.Load()
				flashOn.Store(on)
				if on {
					flash.Check()
				} else {
					flash.Uncheck()
				}
				cfg.saveSetting(func(s *config.Settings) { s.FlashOnRed = on })
			}
		}()
	}
	startUpdateCheck(&cfg, T)
	auto := systray.AddMenuItemCheckbox(T("menu.startWithSystem"), "", autostart.Enabled())
	go func() {
		for range auto.ClickedCh {
			var err error
			if autostart.Enabled() {
				err = autostart.Disable()
			} else {
				err = autostart.Enable("")
			}
			if err != nil {
				cfg.log.Printf("autostart: %v", err)
			}
			if autostart.Enabled() {
				auto.Check()
			} else {
				auto.Uncheck()
			}
		}
	}()
	systray.AddSeparator()
	report := systray.AddMenuItem(T("menu.testReport"), "")
	go func() {
		for range report.ClickedCh {
			if err := desktop.OpenURL(reportURL(version)); err != nil {
				cfg.log.Printf("open test report form: %v", err)
			}
		}
	}()
	ver := systray.AddMenuItem(T("menu.version", "v", version), "")
	ver.Disable()
	systray.AddSeparator()
	quit := systray.AddMenuItem(T("menu.quit"), "")
	go func() {
		<-quit.ClickedCh
		systray.Quit()
	}()

	cfg.log.Printf("start, %d source(s), language %s, every %v", len(cfg.sources), cfg.lang, cfg.interval)
	prev := state.State(-1)
	tick := 0
	refresh := func() {
		v := poll(cfg.sources, cfg.lang)
		tick++
		// fyne.io/systray on Linux keeps, but never publishes, an icon set while it
		// is still exporting its D-Bus objects. Seen in CI on Ubuntu 26.04: the
		// tooltip said "1 waiting" while the dot stayed grey. So the icon is also
		// re-sent during the first ticks and then now and then, not only on change.
		if v.State != prev || resendIcon(tick) {
			systray.SetIcon(iconBytes(v.State))
		}
		if v.State != prev {
			cfg.log.Printf("%-6s %s", v.State, summary(v))
			if v.State == state.Red && flashOn.Load() && desktop.CanFlash() {
				desktop.FlashClaude()
			}
			prev = v.State
		}
		systray.SetTooltip(truncate("AgentSemaphore: "+v.Tooltip, tooltipLimit))
		rows := menuRows(v, cfg.lang, time.Now())
		shown.Store(rows)
		for i, it := range items {
			if i < len(rows) {
				title := rows[i].Text
				if menuIcons {
					title = setRowIcon(it, &rowIcons[i], rows[i])
				}
				it.SetTitle(title)
				if rows[i].clickable() {
					it.Enable()
				} else {
					it.Disable()
				}
				it.Show()
			} else {
				it.Hide()
			}
		}
		if extra := len(rows) - maxMenuRows; extra > 0 {
			more.SetTitle(fmt.Sprintf("+%d …", extra))
			more.Show()
		} else {
			more.Hide()
		}
	}
	go func() {
		refresh()
		t := time.NewTicker(cfg.interval)
		defer t.Stop()
		for range t.C {
			refresh()
		}
	}()
}

func summary(v aggregate.View) string {
	s := ""
	for _, x := range v.Sessions {
		if x.State == v.State {
			if s != "" {
				s += "; "
			}
			s += x.Name
			if x.Detail != "" {
				s += " [" + x.Detail + "]"
			}
		}
	}
	return s
}

// tooltipLimit: Windows 11 showed only the first 63 characters of the tray
// tooltip (alpha.8 on ARM64, 2026-12-03), although the API takes 127. Other
// systems show longer tooltips; 127 keeps them reasonable.
const tooltipLimitWindows = 63

var tooltipLimit = map[bool]int{true: tooltipLimitWindows, false: 127}[runtime.GOOS == "windows"]

// truncate keeps s within max UTF-16 units, the last one an "…" when cut,
// cutting on a rune boundary.
func truncate(s string, max int) string {
	units := 0
	for i, r := range s {
		n := 1
		if r > 0xFFFF {
			n = 2
		}
		if units+n > max-1 {
			return s[:i] + "…"
		}
		units += n
	}
	return s
}

// leftClickOpensClaude: on macOS fyne.io/systray (v1.12.2, systray_darwin.m)
// sends every click on the menu bar item, right and Control clicks included,
// to the left-click handler, so with one set the menu could never be opened.
// There a click shows the menu, as menu bar items usually do, and Claude is
// opened from its "Open Claude" item.
func leftClickOpensClaude(goos string) bool { return goos != "darwin" }
