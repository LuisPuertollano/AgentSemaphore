package main

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"time"

	"fyne.io/systray"

	"github.com/LuisPuertollano/AgentSemaphore/internal/config"
	"github.com/LuisPuertollano/AgentSemaphore/internal/desktop"
	"github.com/LuisPuertollano/AgentSemaphore/internal/update"
)

// startUpdateCheck adds the opt-in "new version" switch and the row that
// appears when a newer release exists. While the switch is off, nothing is
// ever sent anywhere.
func startUpdateCheck(cfg *trayConfig, T func(string, ...string) string) {
	checker := update.New(filepath.Dir(cfg.settingsPath), version)
	var on atomic.Bool
	on.Store(cfg.settings.UpdateCheck)

	row := systray.AddMenuItem("", "")
	row.Hide()
	var page atomic.Value // release page URL of the row
	show := func() {
		if r, ok := checker.Available(); ok && on.Load() {
			page.Store(r.URL)
			row.SetTitle(T("menu.updateAvailable", "v", r.Tag))
			row.Show()
		} else {
			row.Hide()
		}
	}
	go func() {
		for range row.ClickedCh {
			if u, ok := page.Load().(string); ok {
				if err := desktop.OpenURL(u); err != nil {
					cfg.log.Printf("open release page: %v", err)
				}
			}
		}
	}()

	toggle := systray.AddMenuItemCheckbox(T("menu.updateCheck"), "", on.Load())
	wake := make(chan struct{}, 1)
	go func() {
		for range toggle.ClickedCh {
			v := !on.Load()
			on.Store(v)
			if v {
				toggle.Check()
			} else {
				toggle.Uncheck()
			}
			cfg.saveSetting(func(s *config.Settings) { s.UpdateCheck = v })
			show()
			select {
			case wake <- struct{}{}:
			default:
			}
		}
	}()

	go func() {
		show()
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if on.Load() && checker.Due() {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				if err := checker.Check(ctx); err != nil {
					cfg.log.Printf("update check: %v", err)
				}
				cancel()
				show()
			}
			select {
			case <-t.C:
			case <-wake:
			}
		}
	}()
}
