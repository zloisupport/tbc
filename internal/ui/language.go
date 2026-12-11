package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// initLanguage applies the saved language. It reports false when none has
// been chosen yet; the system language (or Russian) is used meanwhile.
func initLanguage(a fyne.App) bool {
	code := a.Preferences().String(prefLanguage)
	chosen := knownLanguage(code)
	if !chosen {
		code = systemLanguage()
		if code == "" {
			code = "ru"
		}
	}
	setLanguage(code)
	applyFyneLanguage()
	return chosen
}

// languageNames are the native names of the languages, in display order.
func languageNames() []string {
	names := make([]string, len(languages))
	for i, l := range languages {
		names[i] = l.Native
	}
	return names
}

func languageByName(name string) string {
	for _, l := range languages {
		if l.Native == name {
			return l.Code
		}
	}
	return ""
}

func languageName(code string) string {
	for _, l := range languages {
		if l.Code == code {
			return l.Native
		}
	}
	return languages[0].Native
}

// showLanguageScreen asks for the interface language on the first start.
// The texts on the screen follow the selection at once.
func showLanguageScreen(a fyne.App, w fyne.Window, onChosen func()) {
	title := widget.NewLabelWithStyle("", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})
	title.SizeName = theme.SizeNameSubHeadingText
	prompt := widget.NewLabel("")
	prompt.Alignment = fyne.TextAlignCenter
	next := widget.NewButton("", nil)
	next.Importance = widget.HighImportance

	relabel := func() {
		title.SetText(T("language.title"))
		prompt.SetText(T("language.prompt"))
		next.SetText(T("common.continue"))
	}
	choice := widget.NewRadioGroup(languageNames(), func(name string) {
		if code := languageByName(name); code != "" {
			setLanguage(code)
			relabel()
		}
	})
	choice.Required = true
	choice.SetSelected(languageName(currentLanguage()))
	relabel()

	next.OnTapped = func() {
		a.Preferences().SetString(prefLanguage, currentLanguage())
		applyFyneLanguage()
		onChosen()
	}
	logo := widget.NewIcon(a.Icon())
	box := container.NewVBox(
		container.NewCenter(container.NewGridWrap(fyne.NewSquareSize(96), logo)),
		title, prompt,
		container.NewCenter(choice),
		container.NewCenter(next),
	)
	w.SetContent(container.NewBorder(nil, nil, nil, nil,
		container.NewVBox(layout.NewSpacer(), container.NewCenter(box), layout.NewSpacer())))
}
