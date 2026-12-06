// Package source defines what a detection source reports. Each source (Claude
// Code session files, Claude Desktop notifications, other agents...) lives in
// its own sub-package and knows nothing about the tray.
package source

import (
	"time"

	"github.com/LuisPuertollano/AgentSemaphore/internal/state"
)

// Session is one agent session (or one pending notification) a source found.
type Session struct {
	Name   string      // what the user recognises: session name, folder, chat title
	State  state.State // Red, Orange, Green or Grey
	Detail string      // e.g. "permission prompt", or why the state is unknown
	// Since is when the session entered this state (zero when the source does
	// not know). Only shown and sorted on; it never changes the colour.
	Since time.Time
	// Open is what a click on the session's menu row opens.
	Open Target
	// SessionID is the agent's own session id, when the source knows it.
	SessionID string
	// Context: how full the session's context is, ready to show
	// ("42 % of 400k"), or empty. Menu only; it never changes the colour.
	Context string
}

// Target is what a menu row opens: Claude Desktop, or a folder in an editor.
// The zero value opens nothing (the row is not clickable).
type Target struct {
	Claude bool   // bring Claude Desktop to the front
	Dir    string // else: open this folder
	Editor string // preferred editor for Dir (e.g. "code"), else the user's choice
	Pid    int    // the agent process: first try to bring its terminal or editor window to the front
	Name   string // the session's name, to tell its window from others of the same program
}

// Health says whether the source could be read at all.
type Health int

const (
	// OK: read fine (it may still have found no sessions).
	OK Health = iota
	// Absent: the agent is not installed or has never run here. Not an error.
	Absent
	// Error: the source exists but could not be read, or its format changed.
	// The tray shows grey: a red could be hidden.
	Error
)

// Result is what one poll of a source returns.
type Result struct {
	Source   string // stable id, also the i18n key suffix: "source.<id>"
	Health   Health
	Detail   string // error detail when Health == Error
	Sessions []Session
}

// Source is implemented by every detection source. Poll must not block for
// long and must never panic on unexpected data.
type Source interface {
	ID() string
	Poll() Result
}
