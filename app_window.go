package main

import "github.com/wailsapp/wails/v3/pkg/application"

const (
	compactWindowWidth   = 420
	compactWindowHeight  = 660
	expandedWindowWidth  = 790
	expandedWindowHeight = 540
)

// GetState returns the current application state.
func (a *AppService) GetState() AppState {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return AppState{
		Connected:        a.connected,
		ActiveProfileID:  a.activeProfileID,
		ActiveMode:       a.activeMode,
		ActiveTunBackend: a.tunMgr.ActiveZeltunBackend(),
		CoreVersion:      a.xrayMgr.Version(),
		Settings:         a.store.GetSettings(),
	}
}

// GetWindowExpanded reports whether the main window is currently in Expanded Landscape mode.
func (a *AppService) GetWindowExpanded() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.windowExpanded
}

// SetWindowExpanded switches the main window cleanly between Compact (420x660)
// and Expanded Landscape (790x540) using an atomic center-anchored resize.
func (a *AppService) SetWindowExpanded(expanded bool) bool {
	if a.app == nil {
		return a.GetWindowExpanded()
	}
	w, ok := a.app.Window.GetByName("main")
	if !ok || w == nil {
		return a.GetWindowExpanded()
	}

	targetW, targetH := compactWindowWidth, compactWindowHeight
	if expanded {
		targetW, targetH = expandedWindowWidth, expandedWindowHeight
	}

	cur := w.Bounds()
	nextX := cur.X + (cur.Width-targetW)/2
	nextY := cur.Y + (cur.Height-targetH)/2

	if scr, err := w.GetScreen(); err == nil && scr != nil {
		work := scr.WorkArea
		if work.Width > 0 && work.Height > 0 {
			const edgeMargin = 8
			marginX := edgeMargin
			if work.Width <= targetW+edgeMargin*2 {
				marginX = 0
			}
			marginY := edgeMargin
			if work.Height <= targetH+edgeMargin*2 {
				marginY = 0
			}
			minX := work.X + marginX
			maxX := work.X + work.Width - targetW - marginX
			minY := work.Y + marginY
			maxY := work.Y + work.Height - targetH - marginY
			nextX = clampInt(nextX, minX, maxX)
			nextY = clampInt(nextY, minY, maxY)
		}
	}

	// Widen bounds before SetBounds so WM_GETMINMAXINFO does not clamp the resize,
	// then lock constraints to the active mode's exact dimensions.
	w.SetMinSize(compactWindowWidth, expandedWindowHeight)
	w.SetMaxSize(expandedWindowWidth, compactWindowHeight)
	w.SetBounds(application.Rect{
		X:      nextX,
		Y:      nextY,
		Width:  targetW,
		Height: targetH,
	})
	w.SetMinSize(targetW, targetH)
	w.SetMaxSize(targetW, targetH)

	a.mu.Lock()
	a.windowExpanded = expanded
	if a.store != nil {
		st := a.store.GetSettings()
		st.WindowExpanded = expanded
		st.WindowExpandedConfigured = true
		_ = a.store.UpdateSettings(st)
	}
	a.mu.Unlock()
	return expanded
}

func clampInt(v, minVal, maxVal int) int {
	if maxVal < minVal {
		return minVal
	}
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

// Quit terminates the desktop application cleanly.
func (a *AppService) Quit() {
	if a.store != nil {
		_ = a.store.Flush()
	}
	if a.app != nil {
		a.app.Quit()
	}
}

// HideWindow hides the main window to the system tray (WindowHide triggers async memory trim).
func (a *AppService) HideWindow() {
	if a.app != nil {
		if w, ok := a.app.Window.GetByName("main"); ok {
			w.Hide()
		}
	}
}

// ShowWindow restores and focuses the main window.
func (a *AppService) ShowWindow() {
	if a.app != nil {
		if w, ok := a.app.Window.GetByName("main"); ok {
			wasHidden := !w.IsVisible()
			w.Show()
			w.Focus()
			if wasHidden {
				a.onWindowRestoredFromTray("tray")
			}
		}
	}
}
