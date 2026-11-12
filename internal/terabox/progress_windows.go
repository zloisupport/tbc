//go:build windows

package terabox

import (
	"io"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var fillConsoleOutputCharacterW = windows.NewLazySystemDLL("kernel32.dll").NewProc("FillConsoleOutputCharacterW")

// winScreen redraws the progress block through the Win32 console API. Escape
// sequences are not interpreted by the classic Windows console, so cursor
// movement and erasing must go through these calls.
type winScreen struct {
	out   io.Writer
	file  *os.File
	lines int
}

func newProgressScreen(out io.Writer) progressScreen {
	f, ok := out.(*os.File)
	if !ok {
		return nil
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil
	}

	var buf windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(f.Fd()), &buf); err != nil {
		// Not a Win32 console (for example, a pty from an SSH client or a
		// Cygwin terminal). Those normally understand ANSI sequences.
		return &ansiScreen{out: out}
	}
	return &winScreen{out: out, file: f}
}

func (s *winScreen) draw(text string, lines int) {
	s.erase()
	// The first draw may start in the middle of a line left by earlier output.
	io.WriteString(s.out, "\r")
	io.WriteString(s.out, text)
	s.lines = lines
}

func (s *winScreen) clear() {
	s.erase()
}

func (s *winScreen) width() int {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(s.file.Fd()), &info); err != nil {
		return 0
	}
	return int(info.Window.Right-info.Window.Left) + 1
}

// erase moves the cursor to the first line of the previous block and blanks
// those lines.
func (s *winScreen) erase() {
	if s.lines <= 0 {
		return
	}

	handle := windows.Handle(s.file.Fd())
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(handle, &info); err != nil {
		s.lines = 0
		return
	}

	y := int32(info.CursorPosition.Y) - int32(s.lines)
	if y < 0 {
		y = 0
	}
	pos := windows.Coord{X: info.Window.Left, Y: int16(y)}
	if err := windows.SetConsoleCursorPosition(handle, pos); err != nil {
		s.lines = 0
		return
	}

	count := uint32(int32(info.Window.Right)-int32(pos.X)+1) * uint32(s.lines)
	if count == 0 {
		s.lines = 0
		return
	}
	var written uint32
	fillConsoleOutputCharacterW.Call(
		uintptr(handle),
		uintptr(' '),
		uintptr(count),
		uintptr(uint32(uint16(pos.X))|uint32(uint16(pos.Y))<<16),
		uintptr(unsafe.Pointer(&written)),
	)
	s.lines = 0
}
