package ui

// Support for phones and tablets (Android): there the program has no working
// folder with a cookie file, no environment variables and no free access to
// the file system, so
//   - the cookie is entered on a sign-in screen and kept in the app's
//     preferences (this screen is also shown on desktops without a cookie);
//   - the TeraBox address is detected, since the session only works on the
//     frontend it was issued by;
//   - files are uploaded and saved through the system file dialogs, with a
//     copy in the app's own storage in between.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tbc/internal/terabox"
	"tbc/internal/util"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// appID identifies the application (required on Android for preferences
// and storage).
const appID = "io.github.zloisupport.tbc"

const (
	prefCookie  = "cookie"
	prefBaseURL = "base_url"
)

// knownBaseURLs are the TeraBox web frontends tried after the configured one.
var knownBaseURLs = []string{
	"https://dm.terabox.com",
	"https://www.terabox.com",
	"https://www.1024tera.com",
	"https://www.terabox.app",
}

func isMobile() bool {
	return fyne.CurrentDevice().IsMobile()
}

// candidateBaseURLs lists the addresses to try, the preferred one first.
func candidateBaseURLs(preferred string) []string {
	var urls []string
	add := func(u string) {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		if u == "" {
			return
		}
		if !strings.Contains(u, "://") {
			u = "https://" + u
		}
		for _, have := range urls {
			if strings.EqualFold(have, u) {
				return
			}
		}
		urls = append(urls, u)
	}
	add(preferred)
	add(os.Getenv(terabox.BaseURLEnvName))
	for _, u := range knownBaseURLs {
		add(u)
	}
	return urls
}

// connectDetect signs in at the first address where both the login and
// listing the root folder work. It returns the client and its address.
func connectDetect(cookie, preferred string) (*terabox.Client, string, error) {
	var firstErr error
	var loggedIn *terabox.Client
	var loggedInURL string
	for _, base := range candidateBaseURLs(preferred) {
		client, err := terabox.NewClientWithBaseURL(cookie, base, nil)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if _, err := client.List(terabox.ListOptions{RemoteDir: "/", OrderBy: terabox.OrderByName}); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if loggedIn == nil {
				loggedIn, loggedInURL = client, base
			}
			continue
		}
		return client, base, nil
	}
	if loggedIn != nil {
		return loggedIn, loggedInURL, nil
	}
	if firstErr == nil {
		firstErr = errors.New(T("login.no_addresses"))
	}
	return nil, "", firstErr
}

// savedCookie is the cookie from the usual places (cookie file, environment)
// or, failing that, the one entered on the sign-in screen.
func savedCookie(a fyne.App) string {
	if c, err := util.GetCookie(""); err == nil && strings.TrimSpace(c) != "" {
		return c
	}
	return strings.TrimSpace(a.Preferences().String(prefCookie))
}

// normalizeCookie accepts "ndus=…", a whole Cookie header or a bare ndus
// value.
func normalizeCookie(input string) (string, error) {
	s := strings.TrimSpace(input)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "Cookie:"), "cookie:")
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", errors.New(T("login.paste_cookie"))
	}
	if !strings.Contains(s, "=") {
		s = "ndus=" + s
	}
	if !strings.Contains(s, "ndus=") {
		return "", errors.New(T("login.no_ndus"))
	}
	if strings.Contains(strings.ToLower(s), "сюда") {
		return "", errors.New(T("login.placeholder_left"))
	}
	return s, nil
}

// settingsPathFor is where the GUI settings are kept: the usual config
// folder on desktops, the app's private storage on phones.
func settingsPathFor(a fyne.App) string {
	if isMobile() {
		if root := a.Storage().RootURI(); root != nil {
			return filepath.Join(root.Path(), settingsFileName)
		}
	}
	return defaultSettingsPath()
}

// appDir is a folder in the app's own storage, created if needed.
func appDir(a fyne.App, name string) (string, error) {
	root := a.Storage().RootURI()
	if root == nil {
		return "", errors.New(T("storage.unavailable"))
	}
	dir := filepath.Join(root.Path(), name)
	return dir, os.MkdirAll(dir, 0o700)
}

// showLoginScreen replaces the window content with the sign-in form.
// onConnected is called on the UI thread with the signed-in client.
func showLoginScreen(a fyne.App, w fyne.Window, problem string, onConnected func(*terabox.Client)) {
	title := widget.NewLabelWithStyle(T("login.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	help := widget.NewLabel(T("login.help"))
	help.Wrapping = fyne.TextWrapWord

	cookie := widget.NewMultiLineEntry()
	cookie.SetPlaceHolder(T("login.cookie_placeholder"))
	cookie.Wrapping = fyne.TextWrapBreak
	cookie.SetMinRowsVisible(3)
	cookie.SetText(a.Preferences().String(prefCookie))

	baseURL := widget.NewEntry()
	baseURL.SetPlaceHolder(T("login.base_url_placeholder"))
	baseURL.SetText(a.Preferences().String(prefBaseURL))

	errorLabel := widget.NewLabel(problem)
	errorLabel.Wrapping = fyne.TextWrapWord
	errorLabel.Importance = widget.DangerImportance

	activity := widget.NewProgressBarInfinite()
	activity.Hide()

	var signIn *widget.Button
	signIn = widget.NewButton(T("login.sign_in"), func() {
		value, err := normalizeCookie(cookie.Text)
		if err != nil {
			errorLabel.SetText(err.Error())
			return
		}
		preferred := strings.TrimSpace(baseURL.Text)
		signIn.Disable()
		activity.Show()
		activity.Start()
		errorLabel.SetText(T("connect.progress"))
		go func() {
			client, used, err := connectDetect(value, preferred)
			fyne.Do(func() {
				activity.Stop()
				activity.Hide()
				signIn.Enable()
				if err != nil {
					errorLabel.SetText(loginErrorText(err))
					return
				}
				a.Preferences().SetString(prefCookie, value)
				a.Preferences().SetString(prefBaseURL, used)
				onConnected(client)
			})
		}()
	})
	signIn.Importance = widget.HighImportance

	form := container.NewVBox(
		title, help,
		widget.NewLabel("Cookie:"), cookie,
		widget.NewLabel(T("login.base_url")), baseURL,
		signIn, activity, errorLabel,
	)
	w.SetContent(container.NewPadded(container.NewVScroll(form)))
}

func loginErrorText(err error) string {
	return fmt.Sprintf(T("login.failed"), err)
}

// uploadFromDevice lets the user pick a file with the system dialog, copies
// it into the app's storage (Android gives a content stream, not a path)
// and uploads the copy into the current TeraBox folder.
func (s *uiState) uploadFromDevice() {
	d := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		if rc == nil {
			return // cancelled
		}
		defer rc.Close()
		dir, err := appDir(s.app, "upload")
		if err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		name := rc.URI().Name()
		if name == "" || name == "." || name == "/" {
			name = "file"
		}
		local := filepath.Join(dir, name)
		if err := copyToFile(rc, local); err != nil {
			dialog.ShowError(fmt.Errorf(T("mobile.read_failed"), err), s.window)
			return
		}
		s.startUpload([]string{local})
	}, s.window)
	d.Resize(s.window.Canvas().Size())
	d.Show()
}

// downloadToDevice downloads the selected files into the app's storage;
// when one is ready, [uiState.afterDownload] asks where to save it.
func (s *uiState) downloadToDevice() {
	items := s.selectedItems()
	if len(items) == 0 {
		return
	}
	dir, err := appDir(s.app, "download")
	if err != nil {
		dialog.ShowError(err, s.window)
		return
	}
	skipped := 0
	for _, item := range items {
		if item.IsDir != 0 {
			skipped++
			continue
		}
		s.enqueueDownload(item, dir)
	}
	if skipped > 0 {
		dialog.ShowInformation(T("transfer.download"),
			T("mobile.folders_unsupported"), s.window)
	}
}

// afterDownload, on phones, offers to save a downloaded file with the system
// dialog and then removes the copy from the app's storage.
func (s *uiState) afterDownload(job downloadJob, err error) {
	if !isMobile() || err != nil {
		return
	}
	local := filepath.Join(job.destination, job.fileName)
	if _, statErr := os.Stat(local); statErr != nil {
		return
	}
	d := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
		defer os.Remove(local)
		if err != nil {
			dialog.ShowError(err, s.window)
			return
		}
		if wc == nil {
			return // cancelled: the copy is dropped
		}
		if err := copyFromFile(local, wc); err != nil {
			dialog.ShowError(fmt.Errorf(T("mobile.save_failed"), err), s.window)
			return
		}
		s.status.SetText(T("mobile.saved") + job.fileName)
	}, s.window)
	d.SetFileName(job.fileName)
	d.Resize(s.window.Canvas().Size())
	d.Show()
}

func copyToFile(src io.Reader, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, src); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}

func copyFromFile(path string, dst io.WriteCloser) error {
	f, err := os.Open(path)
	if err != nil {
		dst.Close()
		return err
	}
	defer f.Close()
	if _, err := io.Copy(dst, f); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}

// clearAppDir removes leftovers of earlier runs (copies made for uploads
// and downloads that were never saved).
func clearAppDir(a fyne.App, name string) {
	if root := a.Storage().RootURI(); root != nil {
		os.RemoveAll(filepath.Join(root.Path(), name))
	}
}
