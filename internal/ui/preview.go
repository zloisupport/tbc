package ui

// Image viewer: "Открыть" (or a double click) on an image shows it in a
// dialog with ← / → to step through the other images of the folder. The
// server thumbnail is shown at once; the original is then downloaded into
// memory when Go can decode it and it is not too large.

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"path"
	"strings"

	"tbc/internal/terabox"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// maxPreviewOriginal is the largest original loaded into the viewer.
const maxPreviewOriginal = 40 << 20

// previewExtensions are images the viewer accepts; decodableExtensions are
// those Go can decode, so their original can be shown instead of the
// server's thumbnail.
var (
	previewExtensions   = []string{".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp", ".heic", ".heif", ".tif", ".tiff"}
	decodableExtensions = []string{".jpg", ".jpeg", ".png", ".gif"}
)

func hasExtension(name string, list []string) bool {
	ext := strings.ToLower(path.Ext(name))
	for _, e := range list {
		if ext == e {
			return true
		}
	}
	return false
}

// canPreview reports whether item is an image the viewer can show.
func canPreview(item *terabox.Item) bool {
	if item == nil || item.IsDir != 0 {
		return false
	}
	return item.Category == terabox.CategoryImage || hasExtension(item.Name, previewExtensions)
}

// wantsOriginal reports whether the original file is worth downloading.
func wantsOriginal(item *terabox.Item) bool {
	return hasExtension(item.Name, decodableExtensions) && item.Size > 0 && int64(item.Size) <= maxPreviewOriginal
}

// largestThumbnail is the biggest preview the server made for item.
func largestThumbnail(item *terabox.Item) string {
	for _, u := range []string{item.Thumbs.URL3, item.Thumbs.URL2, item.Thumbs.URL1, item.Thumbs.Icon} {
		if u != "" {
			return u
		}
	}
	return ""
}

type imagePreview struct {
	s      *uiState
	images []*terabox.Item
	index  int

	dialog   *dialog.CustomDialog
	picture  *canvas.Image
	info     *widget.Label
	activity *widget.ProgressBarInfinite
	previous *widget.Button
	next     *widget.Button

	cancel context.CancelFunc
	shown  int // generation of the image on screen, to drop late results
}

// openPreview shows the viewer for item, with the other images of the
// current listing reachable by ← and →.
func (s *uiState) openPreview(item *terabox.Item) {
	if !canPreview(item) || s.client == nil {
		return
	}
	p := &imagePreview{s: s}
	for _, it := range s.items {
		if canPreview(it) {
			if it.Path == item.Path {
				p.index = len(p.images)
			}
			p.images = append(p.images, it)
		}
	}
	if len(p.images) == 0 {
		return
	}

	p.picture = canvas.NewImageFromImage(nil)
	p.picture.FillMode = canvas.ImageFillContain
	p.picture.ScaleMode = canvas.ImageScaleSmooth
	p.info = widget.NewLabel("")
	p.info.Alignment = fyne.TextAlignCenter
	p.info.Truncation = fyne.TextTruncateEllipsis
	p.activity = widget.NewProgressBarInfinite()
	p.previous = widget.NewButtonWithIcon("", theme.NavigateBackIcon(), func() { p.step(-1) })
	p.next = widget.NewButtonWithIcon("", theme.NavigateNextIcon(), func() { p.step(1) })
	download := widget.NewButtonWithIcon(T("action.download"), theme.DownloadIcon(), func() {
		current := p.images[p.index]
		p.close()
		s.selectPath(current.Path)
		s.download()
	})

	bottom := container.NewVBox(p.activity,
		container.NewBorder(nil, nil, p.previous, container.NewHBox(download, p.next), p.info))
	content := container.NewBorder(nil, bottom, nil, nil, p.picture)
	p.dialog = dialog.NewCustom(T("preview.title"), T("common.close"), content, s.window)
	p.dialog.SetOnClosed(func() {
		if p.cancel != nil {
			p.cancel()
		}
		if s.preview == p {
			s.preview = nil
		}
	})
	p.dialog.Resize(fitDialog(s.window, fyne.NewSize(960, 720)))
	s.preview = p
	p.show()
	p.dialog.Show()
}

func (p *imagePreview) close() {
	p.dialog.Hide()
}

func (p *imagePreview) step(delta int) {
	i := p.index + delta
	if i < 0 || i >= len(p.images) {
		return
	}
	p.index = i
	p.show()
}

// show puts the current image on screen: the cached thumbnail at once,
// then the larger versions as they arrive.
func (p *imagePreview) show() {
	if p.cancel != nil {
		p.cancel()
	}
	p.shown++
	gen := p.shown
	item := p.images[p.index]

	setButtonEnabled(p.previous, p.index > 0)
	setButtonEnabled(p.next, p.index < len(p.images)-1)
	p.setInfo(item, T("preview.loading"))
	p.picture.Image = p.s.thumbs.get(item)
	p.picture.Refresh()
	p.activity.Show()
	p.activity.Start()

	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	client := p.s.client
	go func() {
		var shown image.Image
		if url := largestThumbnail(item); url != "" {
			if data, err := client.FetchThumbnail(ctx, url); err == nil {
				if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
					shown = img
					p.deliver(gen, img, item, "")
				}
			}
		}
		if !wantsOriginal(item) {
			note := T("preview.thumbnail_only")
			if shown == nil {
				note = T("preview.unavailable")
			}
			p.deliver(gen, nil, item, note)
			p.done(gen)
			return
		}
		p.deliver(gen, nil, item, T("preview.loading_original"))
		data, err := client.FetchFile(ctx, item.Path, item.FileId, maxPreviewOriginal)
		if ctx.Err() != nil {
			return
		}
		switch {
		case err != nil:
			p.deliver(gen, nil, item, T("preview.original_failed")+err.Error())
		default:
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				p.deliver(gen, nil, item, T("preview.original_bad")+err.Error())
			} else {
				p.deliver(gen, img, item, "")
			}
		}
		p.done(gen)
	}()
}

// deliver shows img (when not nil) and note, unless the user has moved to
// another image meanwhile.
func (p *imagePreview) deliver(gen int, img image.Image, item *terabox.Item, note string) {
	fyne.Do(func() {
		if gen != p.shown {
			return
		}
		if img != nil {
			p.picture.Image = img
			p.picture.Refresh()
		}
		p.setInfo(item, note)
	})
}

func (p *imagePreview) done(gen int) {
	fyne.Do(func() {
		if gen == p.shown {
			p.activity.Stop()
			p.activity.Hide()
		}
	})
}

func (p *imagePreview) setInfo(item *terabox.Item, note string) {
	text := fmt.Sprintf(T("preview.info"), item.Name, formatSize(uint64(item.Size), false), p.index+1, len(p.images))
	if note != "" {
		text += "  ·  " + note
	}
	p.info.SetText(text)
}

// typedKey handles ←, → and Esc while the viewer is open.
func (p *imagePreview) typedKey(ev *fyne.KeyEvent) bool {
	switch ev.Name {
	case fyne.KeyLeft:
		p.step(-1)
	case fyne.KeyRight:
		p.step(1)
	case fyne.KeyEscape:
		p.close()
	default:
		return false
	}
	return true
}

// selectPath selects the listed item with remote path p, if any.
func (s *uiState) selectPath(p string) {
	for i, item := range s.items {
		if item.Path == p {
			s.selectOnly(i)
			return
		}
	}
}
