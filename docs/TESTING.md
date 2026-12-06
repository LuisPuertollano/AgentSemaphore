# How to test AgentSemaphore

Thank you for trying it. This page says what to install, what to look at and how to report it.
It is kept up to date with every release; the section **What to check now** changes most often.

A report takes about five minutes. "All fine" is a useful report too:
**[send a test report](https://github.com/LuisPuertollano/AgentSemaphore/issues/new?template=test-report.yml)**.

## What to check now

Newest pre-release: **v0.1.0-alpha.8** (2026-12-03). Already checked on a real machine: Windows 11 ARM64
with Claude Desktop and Claude Code. Everything else has been tested in CI only, so it needs you most:

| Where | What we most want to know |
|---|---|
| **macOS** (Apple silicon or Intel) | Does the dot appear in the menu bar? Does a **click open its menu** (new in alpha.6; checked in CI through the Accessibility API, not yet on a real Mac)? Does it turn red while Claude Code waits for you? Is there **no** Dock icon? Intel Macs: the same (run in CI on macOS 15 Intel, not yet on a real Intel Mac) |
| **Linux desktops** (GNOME, KDE Plasma, Cinnamon, XFCE, …) | Does the dot appear in the panel, with the right colour, tooltip and menu? GNOME 50 with the AppIndicator extension and KDE Plasma 6.6 (X11 session) are checked in CI on virtual displays (Ubuntu 26.04): reports from real sessions, Plasma on Wayland, other versions and other desktops are what we lack |
| **Copilot CLI, Codex CLI, Gemini CLI** (any system) | After `agentsemaphore hooks install <agent>`: red when the agent asks you something, orange while it works, green when it is done ([docs/AGENTS.md](AGENTS.md)) |
| **Windows x64** | The same as on ARM64: dot, red on a Claude Desktop notification, left click opens Claude |
| **Windows, any** (new in alpha.8) | Click a session in the menu: does **its own terminal or editor window** come to the front (Windows Terminal, VS Code, Cursor, a classic console), also when minimized? |
| **Claude Code plan usage** (any system; "limit reached" new in alpha.7) | After `agentsemaphore usage install claude`: does the menu show your 5-hour and weekly usage? If you hit a usage limit, does it say "limit reached", and does that go once the limit resets? ([docs/USAGE.md](USAGE.md)) |

In `main`, not yet in a release (testers on a release can skip this):
- **Windows:** with several Windows Terminal windows, a click on a Claude Code session now brings **the window
  that holds its tab** (in alpha.8 it brought the front Windows Terminal window, which could be another one).
  It still cannot switch to the tab inside that window. The log (`agentsemaphore.log`) says how each window was
  found: "focus pid …: console" is the exact one.
- **Windows:** each session row in the menu now has a real coloured dot (in alpha.8 the emoji dots all
  looked grey there), the tooltip leaves out "0 …" counts and fits Windows' 63 characters, and a waiting
  Claude Code session of Claude Desktop is no longer counted twice (once for its session, once for its
  notification).
- **macOS:** a click on a Claude Code or CLI-agent session brings **its terminal or editor app** (Terminal, iTerm2,
  VS Code, …) to the front, without asking for Accessibility permission. Does it?
- **Linux on X11** (with `xdotool` or `wmctrl` installed): the same click brings the session's own terminal or
  editor window to the front. Not on Wayland, where a program may not raise another's window.

New in alpha.8:
- **Every system:** the menu puts the session that has waited longest first and says how long it has
  waited, e.g. "api  (permission prompt · 6 min)"; idle sessions say "idle · 12 min". Claude Desktop
  notifications count from when they arrived. Please tell us if a time looks wrong.
- **Every system:** a new menu switch, **"Tell me when a new version is out"**, off by default. When you
  turn it on, AgentSemaphore asks GitHub once a day for the newest release and shows "⬆ New version …"
  in the menu, which opens the release page. Nothing is sent while it is off.
- **Every system:** a click on a session in the menu opens it: Claude Desktop for its Code tab sessions and
  notifications (Windows, macOS), VS Code for sessions started from the VS Code extension, and for the rest
  the session's folder in VS Code, Cursor or Windsurf if one is installed, else the file manager. Another
  editor: set `"editor": "zed"` (a program name or path) in `settings.json`. Does it open the right thing?
- **Windows:** a click on a Claude Code or CLI-agent session first brings **its own terminal or editor window**
  to the front (Windows Terminal, VS Code, Cursor, a classic console…); only if none is found does it open the
  folder. It brings the window, not the tab. Does the right window come to the front, also when minimized?
- **Claude Code plan usage** (after `agentsemaphore usage install claude`): each Claude Code session in the menu
  says how full its context is, e.g. "(context 50 % of 400k)", once its status line has shown at least once.
  It is measured against the auto-compact window you chose with `/autocompact` (else the full window, and
  the label says "of the 1M window"). Does it match what you expect, or the follow-up plugin's figure?

New in alpha.7:
- **Every system, Claude Code plan usage:** `agentsemaphore usage install claude` now also adds two Claude Code
  hooks next to yours, and the menu says "⚠ limit reached at HH:MM" while a usage limit stops Claude Code
  (with "resets in …" when known). It never changes the dot; `usage uninstall claude` removes only our
  hooks. Not yet seen with a real usage limit: if you hit one, please tell us whether the line appeared.
- Behind the scenes: CI now also checks the dot in a real GNOME 50 top bar and a KDE Plasma 6.6 panel,
  the menu-bar click on macOS (Apple silicon and Intel), and runs everything on an Intel Mac.

New in alpha.6:
- **macOS:** a click on the dot shows its menu; "Open Claude" is in the menu. In alpha.5 a click opened
  Claude and the menu could not be opened at all
  ([FINDINGS](FINDINGS.md#macos-clicks-and-the-dock-2026-11-18-code-reading-and-ci-no-real-mac)).
- **Every system:** the menu has **"Send a test report…"**, which opens the report form with the title
  (system and architecture) and the version already filled in. The menu also shows the version.
- **Windows:** the flash option is now called "Flash Claude in the taskbar when it turns red". Claude Desktop
  also flashes its own button when a reply arrives, so you may see orange with the option off too.

## 1. Install

The installers fetch the newest release for your machine and check its SHA-256. Nothing needs admin
rights or sudo. Uninstalling removes everything except your settings and log.

**macOS and Linux:**

```sh
curl -fsSL https://raw.githubusercontent.com/LuisPuertollano/AgentSemaphore/main/install/unix/install.sh | bash -s -- --autostart
```

Remove it again with the same line and `--uninstall` instead of `--autostart`.
Details: [install/unix](../install/unix/README.md).

**Windows** (PowerShell 7), from a clone of the repository:

```powershell
git clone https://github.com/LuisPuertollano/AgentSemaphore
pwsh -File AgentSemaphore/install/windows/install.ps1 -FromRelease -Autostart
```

Or with [Scoop](https://scoop.sh), using the newest release tag:
`scoop install https://github.com/LuisPuertollano/AgentSemaphore/releases/download/v0.1.0-alpha.8/agentsemaphore.json`.
Details: [install/windows](../install/windows/README.md).

### macOS notes

- The binary is not notarized: notarization needs a paid Apple account, and the project stays free.
  Files downloaded with `curl`, as the install line does, are normally not quarantined, so Gatekeeper
  lets them run. If macOS still blocks it, run
  `xattr -d com.apple.quarantine ~/.local/bin/agentsemaphore` and start it again.
- The dot sits in the menu bar, near the clock. There is no Dock icon and no window, by design.
- macOS sees Claude Code (CLI and the Desktop app's **Code** tab) and the CLIs with hooks.
  Claude Desktop **chat, Cowork and scheduled tasks are not supported on macOS yet**: on Windows they
  are seen through Windows notifications, which macOS does not offer in the same way.

### Linux notes

- On GNOME the dot needs the AppIndicator extension (Ubuntu has it on by default).
  KDE Plasma shows it natively.

## 2. Use your agents as usual

Work as you normally would for a while, ideally at least once with each of these:
- an agent that **asks you something** or **waits for a permission**: the dot should turn **red**;
- an agent that **works on its own**: **orange**;
- **nothing running**: **green**. **Grey** means a source could not be read (the menu says which).

Hover the dot for a summary; open its menu for the list of sessions and what each one waits for.

## 3. Report

Use the **[test report form](https://github.com/LuisPuertollano/AgentSemaphore/issues/new?template=test-report.yml)**.
It asks for:

- **The version:** `agentsemaphore -version` (on Windows: `agentsemaphore-cli -version`).
- **Optionally, the state as the app sees it**, while a problem is visible: `agentsemaphore -once`
  (Windows: `agentsemaphore-cli -once`). It prints JSON; edit out session or folder names you do not
  want to share.
- **Optionally, the log:** `agentsemaphore.log` in the settings folder:

  | System | Settings folder |
  |---|---|
  | macOS | `~/Library/Application Support/AgentSemaphore` |
  | Linux | `~/.config/AgentSemaphore` |
  | Windows | `%APPDATA%\AgentSemaphore` |

Screenshots of the dot and the menu are very welcome, especially from macOS and Linux desktops not
seen yet.

## Privacy

AgentSemaphore is local only: no accounts, no servers, no telemetry. It never sends anything anywhere,
including your test report: you write that yourself, on GitHub. The one exception is off unless you turn
it on in the menu: "Tell me when a new version is out" asks GitHub's public releases list once a day.
