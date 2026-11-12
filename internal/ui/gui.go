package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

var (
	blue      = color.NRGBA{R: 0x1E, G: 0x88, B: 0xE5, A: 0xFF}
	blueLight = color.NRGBA{R: 0x42, G: 0xA5, B: 0xF5, A: 0xFF}
	blueDark  = color.NRGBA{R: 0x15, G: 0x65, B: 0xC0, A: 0xFF}
	green     = color.NRGBA{R: 0x4C, G: 0xAF, B: 0x50, A: 0xFF}
	grey      = color.NRGBA{R: 0x99, G: 0x99, B: 0x99, A: 0xFF}
	red       = color.NRGBA{R: 0xE5, G: 0x39, B: 0x35, A: 0xFF}
	white     = color.White
)

// ---------- Кликабельная обёртка для любого элемента ----------

type tappable struct {
	widget.BaseWidget
	content fyne.CanvasObject
	onTap   func()
}

func newTappable(content fyne.CanvasObject, onTap func()) *tappable {
	t := &tappable{content: content, onTap: onTap}
	t.ExtendBaseWidget(t)
	return t
}

func (t *tappable) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(t.content)
}

func (t *tappable) Tapped(*fyne.PointEvent) {
	if t.onTap != nil {
		t.onTap()
	}
}

func (t *tappable) Cursor() desktop.Cursor { return desktop.PointerCursor }

// ---------- Layout с фиксированной шириной колонок ----------

type colsLayout struct{ widths []float32 }

func (c *colsLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	var x float32
	for i, o := range objs {
		w := c.widths[i]
		o.Move(fyne.NewPos(x, 0))
		o.Resize(fyne.NewSize(w, size.Height))
		x += w
	}
}

func (c *colsLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	var w, h float32
	for i, o := range objs {
		w += c.widths[i]
		if m := o.MinSize().Height; m > h {
			h = m
		}
	}
	return fyne.NewSize(w, h)
}

var colWidths = []float32{320, 120, 180}

// ---------- Данные ----------

type file struct{ name, size, date string }

var files = []file{
	{"Documents", "-", "2015-07-20 07:00"},
	{"Photos", "-", "2015-07-20 08:00"},
	{"Music", "-", "2015-07-20 09:00"},
	{"Videos", "-", "2015-07-20 10:00"},
	{"Backup", "-", "2015-07-20 11:00"},
}

type task struct{ name, size string }

var tasks = []task{
	{"sunset.jpg", "0B/3.00MB"},
	{"cat.png", "0B/500KB"},
	{"beach.jpg", "0B/2.30MB"},
}

// ---------- Верхняя синяя панель ----------

func buildHeader(onFiles, onTasks func()) fyne.CanvasObject {
	// логотип
	logoTxt := canvas.NewText("tbc-ui", white)
	logoTxt.TextSize = 20
	logo := container.NewHBox(widget.NewIcon(theme.StorageIcon()), logoTxt)

	// аватар + имя + объём
	name := canvas.NewText("Ilon Task", white)
	name.TextSize = 16
	quotaBg := canvas.NewRectangle(blueDark)
	quotaBg.CornerRadius = 8
	quotaTxt := canvas.NewText("838.10MB/2048.00GB", white)
	quotaTxt.TextSize = 11
	quota := container.NewStack(quotaBg, container.NewPadded(quotaTxt))

	avatarBox := container.NewGridWrap(fyne.NewSize(56, 56), widget.NewIcon(theme.AccountIcon()))
	user := container.NewVBox(name, quota)
	left := container.NewVBox(logo, container.NewHBox(avatarBox, user))

	// вкладка «Мой диск» (кликабельная)
	tabBg := canvas.NewRectangle(blueLight)
	tabTxt := canvas.NewText("Мой диск", white)
	tabTxt.TextSize = 12
	tabTxt.Alignment = fyne.TextAlignCenter
	tab := container.NewStack(
		tabBg,
		container.NewVBox(
			layout.NewSpacer(),
			container.NewCenter(widget.NewIcon(theme.StorageIcon())),
			tabTxt,
			layout.NewSpacer(),
		),
	)
	tabBox := container.NewGridWrap(fyne.NewSize(84, 90), newTappable(tab, onFiles))

	// рекламный баннер
	bannerBg := canvas.NewRectangle(white)
	bannerBg.SetMinSize(fyne.NewSize(300, 80))
	bannerTxt := canvas.NewText("ADS BANNER", color.NRGBA{R: 0xE5, G: 0x1C, B: 0x1C, A: 0xFF})
	bannerTxt.TextSize = 36
	banner := container.NewStack(bannerBg, container.NewCenter(bannerTxt))

	// кнопка «Задачи(1)» (кликабельная)
	tasksBg := canvas.NewRectangle(green)
	tasksTxt := canvas.NewText("Задачи(1)", white)
	tasksTxt.TextSize = 12
	tasksBtn := newTappable(container.NewStack(tasksBg, container.NewPadded(tasksTxt)), onTasks)

	row := container.NewBorder(
		nil, nil,
		container.NewHBox(left, tabBox),
		container.NewVBox(layout.NewSpacer(), tasksBtn),
		container.NewPadded(banner),
	)
	return container.NewStack(canvas.NewRectangle(blue), row)
}

// ---------- Страница «Мой диск» ----------

func toolButton(text string, icon fyne.Resource) *widget.Button {
	b := widget.NewButtonWithIcon(text, icon, func() {})
	b.Importance = widget.LowImportance
	return b
}

func buildToolbar() fyne.CanvasObject {
	return container.NewHBox(
		toolButton("Загру.", theme.UploadIcon()),
		toolButton("Скач...", theme.DownloadIcon()),
		toolButton("Обмен", theme.MailSendIcon()),
		toolButton("Удал...", theme.DeleteIcon()),
		toolButton("Нов.папка", theme.FolderNewIcon()),
		toolButton("Переместить", theme.MoveUpIcon()),
		toolButton("Переименовать", theme.DocumentCreateIcon()),
	)
}

func navBar() fyne.CanvasObject {
	mk := func(icon fyne.Resource) *widget.Button {
		b := widget.NewButtonWithIcon("", icon, func() {})
		b.Importance = widget.LowImportance
		return b
	}
	path := widget.NewButtonWithIcon("Мой диск", theme.HomeIcon(), func() {})
	path.Alignment = widget.ButtonAlignLeading

	search := widget.NewEntry()
	search.SetPlaceHolder("Поиск файлов")
	search.ActionItem = widget.NewIcon(theme.SearchIcon())

	left := container.NewHBox(
		mk(theme.NavigateBackIcon()),
		mk(theme.NavigateNextIcon()),
		mk(theme.ViewRefreshIcon()),
	)
	right := container.NewHBox(
		container.NewGridWrap(fyne.NewSize(220, search.MinSize().Height), search),
		mk(theme.GridIcon()),
		mk(theme.ListIcon()),
	)
	return container.NewBorder(nil, nil, left, right, path)
}

func buildHeaderRow() fyne.CanvasObject {
	h := func(t string) *canvas.Text {
		x := canvas.NewText(t, grey)
		x.TextSize = 12
		return x
	}
	return container.New(&colsLayout{widths: colWidths},
		container.NewHBox(widget.NewCheck("", nil), h("Имя файла")),
		h("Размер"),
		h("Изменен"),
	)
}

func buildList() *widget.List {
	return widget.NewList(
		func() int { return len(files) },
		func() fyne.CanvasObject {
			nameBox := container.NewHBox(
				widget.NewCheck("", nil),
				widget.NewIcon(theme.FolderIcon()),
				widget.NewLabel("name"),
			)
			return container.New(&colsLayout{widths: colWidths},
				nameBox, widget.NewLabel("-"), widget.NewLabel("date"))
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			row := o.(*fyne.Container)
			nameBox := row.Objects[0].(*fyne.Container)
			nameBox.Objects[2].(*widget.Label).SetText(files[i].name)
			row.Objects[1].(*widget.Label).SetText(files[i].size)
			row.Objects[2].(*widget.Label).SetText(files[i].date)
		},
	)
}

func buildFilesPage() fyne.CanvasObject {
	top := container.NewVBox(
		buildToolbar(),
		widget.NewSeparator(),
		navBar(),
		widget.NewSeparator(),
		buildHeaderRow(),
	)
	status := widget.NewLabel("5 Пункт")
	return container.NewBorder(top, status, nil, nil, buildList())
}

// ---------- Страница «Задачи» ----------

func newProgress() *widget.ProgressBar {
	p := widget.NewProgressBar()
	p.TextFormatter = func() string { return "" }
	return p
}

func taskRow(t task) fyne.CanvasObject {
	icon := widget.NewIcon(theme.FileImageIcon())

	nameTxt := canvas.NewText(t.name, color.Black)
	nameTxt.TextSize = 14
	sizeTxt := canvas.NewText(t.size, grey)
	sizeTxt.TextSize = 12
	info := container.NewVBox(nameTxt, sizeTxt)

	speed := canvas.NewText("--", grey)
	speed.TextSize = 14

	errTxt := canvas.NewText("Ошибки сети", red)
	errTxt.TextSize = 12
	progress := container.NewGridWrap(fyne.NewSize(150, 16), newProgress())
	status := container.NewVBox(progress, errTxt)

	btn := func(icon fyne.Resource) *widget.Button {
		b := widget.NewButtonWithIcon("", icon, func() {})
		b.Importance = widget.LowImportance
		return b
	}
	actions := container.NewHBox(
		btn(theme.MediaPlayIcon()),
		btn(theme.CancelIcon()),
		btn(theme.FolderOpenIcon()),
	)

	left := container.NewHBox(icon, info)
	right := container.NewHBox(speed, layout.NewSpacer(), status, actions)

	return container.NewVBox(
		container.NewPadded(container.NewBorder(nil, nil, left, right, nil)),
		widget.NewSeparator(),
	)
}

func buildTasksPage() fyne.CanvasObject {
	// строка «Прогресс | полоса | 0 B/s | Старт-все | Удал.-все»
	progressLbl := canvas.NewText("Прогресс", blue)
	progressLbl.TextSize = 12
	total := widget.NewProgressBar()
	total.TextFormatter = func() string { return "0.0%" }
	speed := canvas.NewText("0 B/s", blue)
	speed.TextSize = 12

	summary := container.NewBorder(nil, nil,
		container.NewHBox(widget.NewIcon(theme.DownloadIcon()), progressLbl),
		container.NewHBox(speed,
			widget.NewButton("Старт-все", func() {}),
			widget.NewButton("Удал.-все", func() {}),
		),
		total,
	)

	rows := container.NewVBox()
	for _, t := range tasks {
		rows.Add(taskRow(t))
	}

	downloads := container.NewBorder(
		container.NewVBox(container.NewPadded(summary), widget.NewSeparator()),
		nil, nil, nil,
		container.NewVScroll(rows),
	)

	done := container.NewCenter(widget.NewLabel("Нет выполненных задач"))

	tabs := container.NewAppTabs(
		container.NewTabItem("Загрузка(3)", downloads),
		container.NewTabItem("Выполненные", done),
	)
	return tabs
}

// ---------- Run ----------

func Run() {
	a := app.New()
	w := a.NewWindow("tbc-ui")

	filesPage := buildFilesPage()
	tasksPage := buildTasksPage()
	tasksPage.Hide() // по умолчанию показываем «Мой диск»

	showFiles := func() {
		tasksPage.Hide()
		filesPage.Show()
	}
	showTasks := func() {
		filesPage.Hide()
		tasksPage.Show()
	}

	header := buildHeader(showFiles, showTasks)
	pages := container.NewStack(filesPage, tasksPage)

	w.SetContent(container.NewBorder(header, nil, nil, nil, pages))
	w.Resize(fyne.NewSize(1000, 650))
	w.ShowAndRun()
}
