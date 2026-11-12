//go:build !windows

package terabox

import (
	"io"
	"os"
)

// newProgressScreen enables the in-place progress block for terminals. ANSI
// escape sequences are understood by the usual POSIX terminals.
func newProgressScreen(out io.Writer) progressScreen {
	f, ok := out.(*os.File)
	if !ok {
		return nil
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil
	}
	return &ansiScreen{out: out}
}
