package app

import (
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/pages"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	trayPopupWidth  = 320
	trayPopupHeight = 196
	trayPopupMargin = 12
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
	popup := mygo.NewWindow(mygo.WindowOptions{
		Title:       "ScnuJw",
		Width:       trayPopupWidth,
		Height:      trayPopupHeight,
		Hidden:      true,
		Frameless:   true,
		SkipTaskbar: true,
		AlwaysOnTop: true,
		Transparent: true,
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
	popup.OnBlur(func() {
		popup.Hide()
	})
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
	pt := mygo.Screen.CursorScreenPoint()
	disp := mygo.Screen.DisplayNearestPoint(pt)
	wa := disp.WorkArea
	if wa.Width <= 0 || wa.Height <= 0 {
		wa = mygo.Screen.PrimaryDisplay().WorkArea
	}
	if wa.Width <= 0 || wa.Height <= 0 {
		wa = fallbackWorkArea
	}
	x := wa.X + wa.Width - trayPopupWidth - trayPopupMargin
	y := wa.Y + wa.Height - trayPopupHeight - trayPopupMargin
	if x < wa.X {
		x = wa.X
	}
	if y < wa.Y {
		y = wa.Y
	}
	popup.SetBounds(mygo.Rectangle{X: x, Y: y, Width: trayPopupWidth, Height: trayPopupHeight})
	popup.Show()
	popup.Focus()
}
