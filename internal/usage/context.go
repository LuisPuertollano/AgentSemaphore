package usage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ContextMaxAge: a session's context figure older than this is dropped.
const ContextMaxAge = 24 * time.Hour

// Context is how full one Claude Code session's context is, measured like
// the follow-up plugin does: against the auto-compact window the user chose
// when it ends before the context window, else against the context window.
// Only the session id, these numbers and the time are stored.
type Context struct {
	Session string    `json:"session"`
	Percent float64   `json:"percent"`
	Limit   int       `json:"limit"`   // tokens the percentage is of; 0 if unknown
	Compact bool      `json:"compact"` // Limit is the user's auto-compact window
	SeenAt  time.Time `json:"seenAt"`
}

// Chosen is the auto-compact window the user chose, read the way Claude Code
// documents it (model-config, "Set the auto-compact window"):
// CLAUDE_CODE_AUTO_COMPACT_WINDOW, else modelSettings.<model>.autoCompactWindow,
// else autoCompactWindow in ~/.claude/settings.json. 0: none chosen ("auto",
// whose size Claude Code decides per session and does not report).
type Chosen func(model string) int

// ChosenFrom reads env and the user settings file at settingsPath.
func ChosenFrom(env string, settingsPath string) Chosen {
	return func(model string) int {
		if n := parseWindowEnv(env); n > 0 {
			return n
		}
		data, err := os.ReadFile(settingsPath)
		if err != nil {
			return 0
		}
		var s struct {
			ModelSettings map[string]struct {
				AutoCompactWindow json.Number `json:"autoCompactWindow"`
			} `json:"modelSettings"`
			AutoCompactWindow json.Number `json:"autoCompactWindow"`
		}
		d := json.NewDecoder(strings.NewReader(string(data)))
		d.UseNumber()
		if d.Decode(&s) != nil {
			return 0
		}
		if m, ok := s.ModelSettings[model]; ok {
			if n := positive(m.AutoCompactWindow); n > 0 {
				return n
			}
		}
		return positive(s.AutoCompactWindow)
	}
}

func positive(n json.Number) int {
	v, err := n.Int64()
	if err != nil || v <= 0 {
		return 0
	}
	return int(v)
}

// parseWindowEnv reads CLAUDE_CODE_AUTO_COMPACT_WINDOW: a token count, or
// with k / M; Claude Code raises it to 100k and caps it at 1M.
func parseWindowEnv(v string) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	mult := 1.0
	switch {
	case strings.HasSuffix(v, "k") || strings.HasSuffix(v, "K"):
		mult, v = 1e3, v[:len(v)-1]
	case strings.HasSuffix(v, "M") || strings.HasSuffix(v, "m"):
		mult, v = 1e6, v[:len(v)-1]
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || f <= 0 {
		return 0
	}
	n := int(f * mult)
	return min(max(n, 100_000), 1_000_000)
}

// ParseContext reads session_id, model.id and context_window (used_percentage,
// which is of the full window, and context_window_size). ok is false when
// the session id or the percentage is missing (null early in a session).
func ParseContext(data []byte, chosen Chosen, now time.Time) (Context, bool) {
	var in struct {
		SessionID string `json:"session_id"`
		Model     struct {
			ID string `json:"id"`
		} `json:"model"`
		ContextWindow *struct {
			UsedPercentage *float64 `json:"used_percentage"`
			Size           *float64 `json:"context_window_size"`
		} `json:"context_window"`
	}
	if json.Unmarshal(data, &in) != nil || in.SessionID == "" || in.ContextWindow == nil || in.ContextWindow.UsedPercentage == nil {
		return Context{}, false
	}
	p := *in.ContextWindow.UsedPercentage
	if math.IsNaN(p) || p < 0 || p > 100 {
		return Context{}, false
	}
	c := Context{Session: in.SessionID, Percent: p, SeenAt: now.UTC()}
	if in.ContextWindow.Size == nil || *in.ContextWindow.Size <= 0 {
		return c, true // the window size is unknown: the percentage as reported
	}
	window := int(*in.ContextWindow.Size)
	c.Limit = window
	if chosen != nil {
		if w := chosen(in.Model.ID); w > 0 && w < window {
			c.Percent = p * float64(window) / float64(w)
			c.Limit, c.Compact = w, true
		}
	}
	return c, true
}

// Label is "42 %", "42 % of 400k" or the same "of the 1M window", for the menu.
func (c Context) Label(of, ofWindow string) string {
	pct := fmt.Sprintf("%.0f %%", c.Percent)
	switch {
	case c.Limit == 0:
		return pct
	case c.Compact:
		return pct + " " + strings.ReplaceAll(of, "{n}", TokenLabel(c.Limit))
	}
	return pct + " " + strings.ReplaceAll(ofWindow, "{n}", TokenLabel(c.Limit))
}

// TokenLabel is 400k or 1M, as follow-up writes it.
func TokenLabel(n int) string {
	if n >= 1_000_000 && n%1_000_000 == 0 {
		return fmt.Sprintf("%dM", n/1_000_000)
	}
	return fmt.Sprintf("%dk", int(math.Round(float64(n)/1000)))
}

func contextDir(dir string) string { return filepath.Join(dir, "context") }

func contextFile(dir, session string) string {
	h := sha256.Sum256([]byte(session))
	return filepath.Join(contextDir(dir), hex.EncodeToString(h[:8])+".json")
}

// SaveContext stores c and drops figures older than ContextMaxAge.
func SaveContext(dir string, c Context) error {
	d := contextDir(dir)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	b, _ := json.Marshal(c)
	tmp, err := os.CreateTemp(d, ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	tmp.Close()
	if err := os.Rename(tmp.Name(), contextFile(dir, c.Session)); err != nil {
		return err
	}
	entries, _ := os.ReadDir(d)
	for _, e := range entries {
		if fi, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".json") && c.SeenAt.Sub(fi.ModTime()) > ContextMaxAge {
			os.Remove(filepath.Join(d, e.Name()))
		}
	}
	return nil
}

// ContextOf returns the latest figure for a session, if there is a recent one.
func ContextOf(dir, session string, now time.Time) (Context, bool) {
	if session == "" {
		return Context{}, false
	}
	b, err := os.ReadFile(contextFile(dir, session))
	if err != nil {
		return Context{}, false
	}
	var c Context
	if json.Unmarshal(b, &c) != nil || c.Session != session || now.Sub(c.SeenAt) > ContextMaxAge {
		return Context{}, false
	}
	return c, true
}
