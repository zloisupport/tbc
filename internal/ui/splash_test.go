package ui

import (
	"testing"
	"time"

	"tbc/assets"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestGreeting(t *testing.T) {
	cases := []struct {
		hour int
		res  fyne.Resource
		text string
	}{
		{4, assets.LoginNight, "Доброй ночи!"},
		{5, assets.LoginMorning, "Доброе утро!"},
		{11, assets.LoginMorning, "Доброе утро!"},
		{12, assets.LoginWater, "Добрый день!"},
		{17, assets.LoginWater, "Добрый день!"},
		{19, assets.LoginNight, "Добрый вечер!"},
		{23, assets.LoginNight, "Доброй ночи!"},
	}
	for _, c := range cases {
		res, text := greeting(time.Date(2026, 1, 1, c.hour, 0, 0, 0, time.Local))
		if res != c.res || text != c.text {
			t.Errorf("greeting(%d:00) = %s, %q; want %s, %q", c.hour, res.Name(), text, c.res.Name(), c.text)
		}
	}
}

func TestSplashShowsGreeting(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	s := newSplashScreen(a)
	s.Show()
	if s.remaining() <= 0 {
		t.Error("splash should stay on screen right after it is shown")
	}
	res, text := greeting(time.Now())
	if s.image.Resource != res || s.title.Text != text {
		t.Errorf("splash = %s, %q; want %s, %q", s.image.Resource.Name(), s.title.Text, res.Name(), text)
	}
	s.Close()
}
