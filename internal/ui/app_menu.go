package ui

// The program menu (☰ in the header, or "⋮" on a phone): settings,
// licenses, about and logout, as in the Rust version.

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"tbc/internal/util"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	appVersion    = "0.3.0"
	repositoryURL = "https://github.com/zloisupport/tbc"
	upstreamURL   = "https://github.com/sha5010/tbc"

	prefTheme   = "ui.theme"    // "", "light" or "dark"
	prefOnClose = "ui.on_close" // "" (quit) or "tray"
)

// menuItems are the entries of the program menu.
func (s *uiState) menuItems() []*fyne.MenuItem {
	return []*fyne.MenuItem{
		iconMenuItem(T("menu.settings"), theme.SettingsIcon(), s.showSettings),
		iconMenuItem(T("menu.licenses"), theme.DocumentIcon(), s.showLicenses),
		iconMenuItem(T("menu.about"), theme.InfoIcon(), s.showAbout),
		fyne.NewMenuItemSeparator(),
		iconMenuItem(T("menu.logout"), theme.LogoutIcon(), s.confirmLogout),
	}
}

// newMenuButton is the ☰ button that opens the program menu below itself.
func (s *uiState) newMenuButton() *widget.Button {
	var b *widget.Button
	b = widget.NewButtonWithIcon("", theme.MenuIcon(), func() {
		widget.ShowPopUpMenuAtRelativePosition(fyne.NewMenu("", s.menuItems()...),
			s.window.Canvas(), fyne.NewPos(0, b.Size().Height), b)
	})
	b.Importance = widget.HighImportance
	return b
}

// --- Settings ---------------------------------------------------------------

func (s *uiState) showSettings() {
	prefs := s.app.Preferences()

	var form []*widget.FormItem

	var downloadDir *widget.Entry
	if !isMobile() {
		downloadDir = widget.NewEntry()
		downloadDir.SetText(s.downloadDir)
		downloadDir.SetPlaceHolder(T("settings.download_dir_unset"))
		browse := widget.NewButtonWithIcon("", theme.FolderOpenIcon(), func() {
			newPathPicker(s.window, downloadDir.Text, pickDownloadFolder, func(_ []string, dir string) {
				downloadDir.SetText(dir)
			}).Show()
		})
		form = append(form, widget.NewFormItem(T("settings.download_dir"),
			container.NewBorder(nil, nil, nil, browse, downloadDir)))
	}

	viewOptions := []string{T("view.list"), T("view.grid")}
	view := widget.NewRadioGroup(viewOptions, nil)
	view.Horizontal = true
	view.SetSelected(viewOptions[0])
	if s.viewMode == viewGrid {
		view.SetSelected(viewOptions[1])
	}
	form = append(form, widget.NewFormItem(T("settings.view_mode"), view))

	languageSelect := widget.NewSelect(languageNames(), nil)
	languageSelect.SetSelected(languageName(currentLanguage()))
	form = append(form, widget.NewFormItem(T("settings.language"), languageSelect))

	themeOptions := []string{T("theme.system"), T("theme.light"), T("theme.dark")}
	themeValues := []string{"", "light", "dark"}
	themeSelect := widget.NewSelect(themeOptions, nil)
	themeSelect.SetSelected(themeOptions[indexOf(themeValues, prefs.String(prefTheme))])
	form = append(form, widget.NewFormItem(T("settings.theme"), themeSelect))

	closeOptions := []string{T("settings.close_quit"), T("settings.close_tray")}
	closeValues := []string{"", "tray"}
	var closeSelect *widget.Select
	if hasTray(s.app) {
		closeSelect = widget.NewSelect(closeOptions, nil)
		closeSelect.SetSelected(closeOptions[indexOf(closeValues, prefs.String(prefOnClose))])
		hint := widget.NewLabel(T("settings.on_close_hint"))
		hint.Wrapping = fyne.TextWrapWord
		hint.Importance = widget.LowImportance
		form = append(form, widget.NewFormItem(T("settings.on_close"), container.NewVBox(closeSelect, hint)))
	}

	baseURL := widget.NewEntry()
	baseURL.SetText(prefs.String(prefBaseURL))
	baseURL.SetPlaceHolder(T("settings.base_url_hint"))
	form = append(form, widget.NewFormItem(T("settings.base_url"), baseURL))

	settingsFile := widget.NewLabel(s.settings.file)
	settingsFile.Wrapping = fyne.TextWrapBreak
	settingsFile.Importance = widget.LowImportance
	form = append(form, widget.NewFormItem(T("settings.file"), settingsFile))

	d := dialog.NewForm(T("menu.settings"), T("common.save"), T("common.cancel"), form, func(ok bool) {
		if !ok {
			return
		}
		if downloadDir != nil {
			dir := strings.TrimSpace(downloadDir.Text)
			if dir != "" {
				if info, err := os.Stat(dir); err != nil || !info.IsDir() {
					dialog.ShowError(fmt.Errorf(T("settings.error_download_dir"), dir), s.window)
					return
				}
			}
			s.downloadDir = dir
			s.settings.DownloadDir = dir
		}
		mode := viewList
		if view.Selected == viewOptions[1] {
			mode = viewGrid
		}
		if mode != s.viewMode {
			s.setViewMode(mode) // also saves the settings file
		}
		s.saveSettings()

		prefs.SetString(prefTheme, themeValues[indexOf(themeOptions, themeSelect.Selected)])
		applyTheme(s.app)
		if closeSelect != nil {
			prefs.SetString(prefOnClose, closeValues[indexOf(closeOptions, closeSelect.Selected)])
		}

		var restartNotes []string
		if code := languageByName(languageSelect.Selected); code != "" && code != currentLanguage() {
			prefs.SetString(prefLanguage, code)
			// The new language is used from the next start; tell it in
			// that language.
			old := currentLanguage()
			setLanguage(code)
			restartNotes = append(restartNotes, T("settings.language_restart"))
			setLanguage(old)
		}
		newBase := strings.TrimSpace(baseURL.Text)
		if newBase != prefs.String(prefBaseURL) {
			prefs.SetString(prefBaseURL, newBase)
			restartNotes = append(restartNotes, T("settings.saved_restart"))
		}
		if len(restartNotes) > 0 {
			dialog.ShowInformation(T("menu.settings"), strings.Join(restartNotes, "\n\n"), s.window)
		} else if s.status != nil {
			s.status.SetText(T("settings.saved"))
		}
	}, s.window)
	d.Resize(fitDialog(s.window, fyne.NewSize(640, 480)))
	d.Show()
}

func indexOf(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return 0
}

// --- About and licenses -----------------------------------------------------

func linkTo(text, address string) fyne.CanvasObject {
	u, err := url.Parse(address)
	if err != nil {
		return widget.NewLabel(text)
	}
	return widget.NewHyperlink(text, u)
}

func (s *uiState) showAbout() {
	title := widget.NewLabelWithStyle("TeraBox — tbc", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.SizeName = theme.SizeNameSubHeadingText
	desc := widget.NewLabel(T("about.description"))
	desc.Wrapping = fyne.TextWrapWord
	disclaimer := widget.NewLabel(noticeParagraphs()[0])
	disclaimer.Wrapping = fyne.TextWrapWord
	disclaimer.Importance = widget.LowImportance

	details := widget.NewForm(
		widget.NewFormItem(T("about.version"), widget.NewLabel(appVersion)),
		widget.NewFormItem(T("about.interface"), widget.NewLabel("Fyne 2.6, "+runtime.Version())),
		widget.NewFormItem(T("about.platform"), widget.NewLabel(runtime.GOOS+"/"+runtime.GOARCH)),
		widget.NewFormItem(T("about.authors"), wrapLabel(T("about.authors_value"))),
		widget.NewFormItem(T("about.license"), widget.NewLabel("MIT")),
		widget.NewFormItem(T("about.repository"), linkTo(repositoryURL, repositoryURL)),
		widget.NewFormItem(T("about.upstream"), linkTo(upstreamURL, upstreamURL)),
	)
	content := container.NewVBox(title, desc, widget.NewSeparator(), details, widget.NewSeparator(), disclaimer)
	d := dialog.NewCustom(T("menu.about"), T("common.close"), container.NewVScroll(content), s.window)
	d.Resize(fitDialog(s.window, fyne.NewSize(620, 520)))
	d.Show()
}

func wrapLabel(text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	return l
}

type thirdParty struct{ name, license, url string }

// thirdPartyLibraries are the Go modules the program is built from directly.
var thirdPartyLibraries = []thirdParty{
	{"fyne.io/fyne/v2", "BSD-3-Clause", "https://github.com/fyne-io/fyne"},
	{"fyne.io/systray", "Apache-2.0", "https://github.com/fyne-io/systray"},
	{"github.com/joho/godotenv", "MIT", "https://github.com/joho/godotenv"},
	{"github.com/mattn/go-runewidth", "MIT", "https://github.com/mattn/go-runewidth"},
	{"github.com/tidwall/gjson", "MIT", "https://github.com/tidwall/gjson"},
	{"github.com/urfave/cli/v3", "MIT", "https://github.com/urfave/cli"},
	{"golang.org/x/sync, x/sys, x/term", "BSD-3-Clause", "https://cs.opensource.google/go/x"},
	{"resty.dev/v3", "MIT", "https://github.com/go-resty/resty"},
}

func (s *uiState) showLicenses() {
	intro := wrapLabel(T("licenses.intro"))
	rows := container.NewVBox()
	for _, lib := range thirdPartyLibraries {
		rows.Add(container.NewBorder(nil, nil, nil,
			widget.NewLabel(lib.license), linkTo(lib.name, lib.url)))
	}
	note := wrapLabel(T("licenses.note"))
	note.Importance = widget.LowImportance
	content := container.NewVBox(intro, widget.NewSeparator(),
		widget.NewLabelWithStyle(T("licenses.third_party"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		rows, layout.NewSpacer(), note)
	d := dialog.NewCustom(T("menu.licenses"), T("common.close"), container.NewVScroll(content), s.window)
	d.Resize(fitDialog(s.window, fyne.NewSize(620, 520)))
	d.Show()
}

// --- Logout -----------------------------------------------------------------

// hasActiveTransfers reports whether an upload or download is running or
// queued.
func (s *uiState) hasActiveTransfers() bool {
	if s.downloadRunning || len(s.downloadQueue) > 0 || s.preparingUpload {
		return true
	}
	for _, t := range s.transfers {
		if t.status == T("status.running") || t.status == T("status.cancelling") {
			return true
		}
	}
	return false
}

// cookieFileForLogout is the cookie file the program signs in with, if any.
func cookieFileForLogout() string {
	if _, err := os.Stat(util.DefaultCookieFile); err != nil {
		return ""
	}
	if abs, err := filepath.Abs(util.DefaultCookieFile); err == nil {
		return abs
	}
	return util.DefaultCookieFile
}

func (s *uiState) confirmLogout() {
	if s.hasActiveTransfers() {
		dialog.ShowInformation(T("logout.title"), T("logout.transfers_running"), s.window)
		return
	}
	file := cookieFileForLogout()
	envSet := strings.TrimSpace(os.Getenv("TERABOX_COOKIE")) != ""
	var what string
	switch {
	case file != "":
		what = fmt.Sprintf(T("logout.file_deleted"), file)
	case envSet:
		what = T("logout.env_cookie")
	default:
		what = T("logout.saved_cookie")
	}
	msg := wrapLabel(fmt.Sprintf(T("logout.confirm"), what))
	d := dialog.NewCustomConfirm(T("logout.title"), T("logout.confirm_button"), T("common.cancel"), msg, func(ok bool) {
		if !ok {
			return
		}
		if file != "" {
			if err := os.Remove(file); err != nil {
				dialog.ShowError(fmt.Errorf(T("logout.delete_failed"), file, err), s.window)
				return
			}
		}
		s.app.Preferences().RemoveValue(prefCookie)
		s.app.Preferences().RemoveValue(prefNoticeAccepted)
		// The variable may come from .env; forget it in this process so the
		// sign-in screen is not skipped. It is still set for the next start.
		os.Unsetenv("TERABOX_COOKIE")
		if s.preview != nil {
			s.preview.close()
		}
		if s.onLogout != nil {
			s.onLogout()
		}
		if envSet {
			dialog.ShowInformation(T("logout.title"),
				T("logout.env_still_set"),
				s.window)
		}
	}, s.window)
	d.Resize(fitDialog(s.window, fyne.NewSize(520, 260)))
	d.Show()
}

func iconMenuItem(label string, icon fyne.Resource, action func()) *fyne.MenuItem {
	item := fyne.NewMenuItem(label, action)
	item.Icon = icon
	return item
}
