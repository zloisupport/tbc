package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
)

// variantTheme is the default theme fixed to light or dark, whatever the
// system uses.
type variantTheme struct {
	fyne.Theme
	variant fyne.ThemeVariant
}

func (t variantTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return t.Theme.Color(name, t.variant)
}

// applyTheme sets the theme chosen in the settings.
func applyTheme(a fyne.App) {
	switch a.Preferences().String(prefTheme) {
	case "light":
		a.Settings().SetTheme(variantTheme{theme.DefaultTheme(), theme.VariantLight})
	case "dark":
		a.Settings().SetTheme(variantTheme{theme.DefaultTheme(), theme.VariantDark})
	default:
		a.Settings().SetTheme(theme.DefaultTheme())
	}
}

// hasTray reports whether the program can put an icon in the system tray.
func hasTray(a fyne.App) bool {
	if isMobile() {
		return false
	}
	_, ok := a.(desktop.App)
	return ok
}

// setupTray adds the tray icon with "Открыть" (Fyne adds "Выход") and makes
// closing the window hide it to the tray when the settings ask for that.
func setupTray(a fyne.App, w fyne.Window, icon fyne.Resource) {
	desk, ok := a.(desktop.App)
	if !ok || isMobile() {
		return
	}
	show := func() {
		w.Show()
		w.RequestFocus()
	}
	desk.SetSystemTrayMenu(fyne.NewMenu("TeraBox — tbc",
		fyne.NewMenuItem(T("action.open"), show)))
	desk.SetSystemTrayIcon(icon)
	if wnd, ok := desk.(interface{ SetSystemTrayWindow(fyne.Window) }); ok {
		wnd.SetSystemTrayWindow(w) // a click on the icon shows the window
	}
	w.SetCloseIntercept(func() {
		if a.Preferences().String(prefOnClose) == "tray" {
			w.Hide()
			return
		}
		a.Quit()
	})
}
