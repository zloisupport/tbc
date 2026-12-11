package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// prefNoticeAccepted is set once the user has accepted the notice shown on
// the first start; logging out clears it so the notice is shown again.
const prefNoticeAccepted = "notice.accepted"

// noticeParagraphs are the paragraphs of the notice in the current language.
func noticeParagraphs() []string {
	return []string{
		T("notice.unofficial"),
		T("notice.api"),
		T("notice.as_is"),
		T("notice.responsibility"),
	}
}

func noticeAccepted(a fyne.App) bool {
	return a.Preferences().Bool(prefNoticeAccepted)
}

// showNotice replaces the window content with the notice. onAccept runs
// after the user agrees; closing the program is the only other way out.
func showNotice(a fyne.App, w fyne.Window, onAccept func()) {
	title := widget.NewLabelWithStyle(T("notice.title"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	title.SizeName = theme.SizeNameSubHeadingText
	subtitle := widget.NewLabel(T("notice.subtitle"))

	text := container.NewVBox()
	for _, p := range noticeParagraphs() {
		l := widget.NewLabel(p)
		l.Wrapping = fyne.TextWrapWord
		text.Add(l)
	}

	var next *widget.Button
	agreeText := widget.NewLabel(T("notice.agree"))
	agreeText.Wrapping = fyne.TextWrapWord
	agreeCheck := widget.NewCheck("", func(on bool) { setButtonEnabled(next, on) })
	agree := container.NewBorder(nil, nil, agreeCheck, nil, agreeText)
	next = widget.NewButton(T("common.continue"), func() {
		a.Preferences().SetBool(prefNoticeAccepted, true)
		onAccept()
	})
	next.Importance = widget.HighImportance
	next.Disable()
	quit := widget.NewButton(T("common.quit"), a.Quit)

	buttons := container.NewHBox(layout.NewSpacer(), quit, next)
	page := container.NewBorder(
		container.NewVBox(title, subtitle, widget.NewSeparator()),
		container.NewVBox(widget.NewSeparator(), agree, buttons),
		nil, nil,
		container.NewVScroll(text),
	)
	w.SetContent(container.NewPadded(page))
}
