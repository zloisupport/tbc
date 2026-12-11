package ui

import (
	"time"

	"tbc/assets"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

const (
	// splashMinTime is the shortest time the splash stays on screen, so it
	// does not just flash when the connection is quick.
	splashMinTime   = 2500 * time.Millisecond
	splashImageSize = 120
)

// greeting returns the picture and text for the time of day.
func greeting(now time.Time) (fyne.Resource, string) {
	switch h := now.Hour(); {
	case h >= 5 && h < 12:
		return assets.LoginMorning, T("splash.morning")
	case h >= 12 && h < 18:
		return assets.LoginWater, T("splash.day")
	case h >= 18 && h < 23:
		return assets.LoginNight, T("splash.evening")
	default:
		return assets.LoginNight, T("splash.night")
	}
}

// splashScreen is a small borderless window shown while the GUI connects to
// TeraBox: a picture and greeting for the time of day.
type splashScreen struct {
	window   fyne.Window
	image    *canvas.Image
	title    *canvas.Text
	subtitle *widget.Label
	activity *widget.ProgressBarInfinite
	shown    time.Time
}

func newSplashScreen(a fyne.App) *splashScreen {
	var w fyne.Window
	if drv, ok := a.Driver().(desktop.Driver); ok {
		w = drv.CreateSplashWindow()
	} else {
		w = a.NewWindow("TeraBox — tbc")
	}

	res, text := greeting(time.Now())
	s := &splashScreen{window: w}
	s.image = canvas.NewImageFromResource(res)
	s.image.FillMode = canvas.ImageFillContain
	s.image.ScaleMode = canvas.ImageScaleSmooth
	s.image.SetMinSize(fyne.NewSquareSize(splashImageSize))

	s.title = canvas.NewText(text, blue)
	s.title.TextSize = 24
	s.title.TextStyle = fyne.TextStyle{Bold: true}
	s.title.Alignment = fyne.TextAlignCenter

	s.subtitle = widget.NewLabel(T("connect.progress"))
	s.subtitle.Alignment = fyne.TextAlignCenter

	s.activity = widget.NewProgressBarInfinite()

	background := canvas.NewRectangle(theme.Color(theme.ColorNameBackground))
	border := canvas.NewRectangle(nil)
	border.StrokeColor = blueLight
	border.StrokeWidth = 2
	content := container.NewPadded(container.NewVBox(
		container.NewCenter(s.image),
		s.title,
		s.subtitle,
		s.activity,
	))
	w.SetContent(container.NewStack(background, border, container.NewCenter(content)))
	w.Resize(fyne.NewSize(380, 320))
	w.CenterOnScreen()
	return s
}

func (s *splashScreen) Show() {
	s.shown = time.Now()
	s.window.Show()
}

// remaining returns how long the splash should still stay on screen.
func (s *splashScreen) remaining() time.Duration {
	if left := splashMinTime - time.Since(s.shown); left > 0 {
		return left
	}
	return 0
}

func (s *splashScreen) Close() {
	s.activity.Stop()
	s.window.Close()
}
