package app

import (
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/pages"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	trayPopupWidth  = 312
	trayPopupHeight = 168
	trayPopupGap    = 8
)

func (a *App) setupTray() error {
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "scnujw-main",
		Icon:    generateTrayIconPNG(true),
		ToolTip: "ScnuJw",
	})
	if err != nil {
		return err
	}
	a.tray = tray

	menu := mygo.NewMenu([]*mygo.MenuItem{
		{
			ID:    "open",
			Label: "打开主窗口",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.showMainWindow()
			},
		},
		{
			ID:    "sync",
			Label: "立即同步",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.syncAllAsync()
			},
		},
		{Type: mygo.MenuItemSeparator},
		{
			ID:    "quit",
			Label: "退出",
			Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
				a.quitApp()
			},
		},
	})
	tray.SetMenu(menu)
	tray.OnAppearanceChange(func() {
		_ = tray.SetIcon(generateTrayIconPNG(tray.Dark()), false)
	})
	_ = tray.SetIcon(generateTrayIconPNG(tray.Dark()), false)

	tray.OnClick(func() {
		a.toggleTrayPopup()
	})

	// popupWin is created lazily on the first tray click via ensureTrayPopup()
	// so cold start never initializes an unused second GPU window.
	return nil
}

func (a *App) ensureTrayPopup() *mygo.Window {
	if a.popupWin != nil && !a.popupWin.IsDestroyed() {
		return a.popupWin
	}
	if a.tray == nil {
		return nil
	}
	// Native MyGo tray flyout: anchors to the tray icon, auto-fits content height
	// via FitContent (eliminating dead background space), uses Windows 11 native
	// Acrylic + DWM rounded corners + drop shadow, and dismisses cleanly on
	// outside click or Escape without bouncing on repeated tray icon clicks.
	popup := mygo.NewFlyout(mygo.FlyoutOptions{
		Tray:         a.tray,
		Placement:    mygo.PlacementTop,
		Gap:          trayPopupGap,
		Width:        trayPopupWidth,
		MinWidth:     trayPopupWidth,
		MaxWidth:     trayPopupWidth,
		Height:       trayPopupHeight,
		FitContent:   true,
		Focusable:    true,
		Shadow:       true,
		Hidden:       true,
		Vibrancy:     mygo.VibrancyPopover,
		CornerRadius: int(theme.RadiusMD),
		Content: ui.View(func() {
			theme.WatchTheme(func() domain.ThemeMode {
				return a.state.Settings.Get().Theme
			})
			pages.TrayPopupView(a.state)
		}),
	})
	if popup == nil {
		return nil
	}
	a.popupWin = popup
	popup.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			popup.Hide()
		}
	})
	return popup
}

func (a *App) toggleTrayPopup() {
	popup := a.ensureTrayPopup()
	if popup == nil {
		a.showMainWindow()
		return
	}
	if popup.IsVisible() {
		popup.Hide()
		return
	}
	if a.state != nil && a.state.TrayTick != nil {
		a.state.TrayTick.Set(a.state.TrayTick.Peek() + 1)
	}
	popup.Show()
	popup.Focus()
}
