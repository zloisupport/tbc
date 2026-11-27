// Package assets embeds the images used by the desktop GUI.
package assets

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

var (
	//go:embed login_morning.png
	loginMorning []byte
	//go:embed login_night.png
	loginNight []byte
	//go:embed login_water.png
	loginWater []byte
	//go:embed Loading.png
	loading []byte
	//go:embed Empty.png
	empty []byte
	//go:embed Error.png
	errorImage []byte
	//go:embed Head.png
	head []byte
)

var (
	// LoginMorning is shown on the splash screen in the morning and day.
	LoginMorning = fyne.NewStaticResource("login_morning.png", loginMorning)
	// LoginNight is shown on the splash screen in the evening and night.
	LoginNight = fyne.NewStaticResource("login_night.png", loginNight)
	// LoginWater is shown on the splash screen while connecting.
	LoginWater = fyne.NewStaticResource("login_water.png", loginWater)
	// Loading is shown in place of the file list while a folder loads.
	Loading = fyne.NewStaticResource("Loading.png", loading)
	// Empty is shown when a folder or a search has no items.
	Empty = fyne.NewStaticResource("Empty.png", empty)
	// Error is shown when a folder could not be loaded.
	Error = fyne.NewStaticResource("Error.png", errorImage)
	// Head is the user picture in the header of the main window.
	Head = fyne.NewStaticResource("Head.png", head)
)
