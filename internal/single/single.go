// Package single keeps the GUI to one running copy per settings file. A
// second start asks the first one to show its window and exits.
package single

import (
	"fmt"
	"hash/fnv"
)

// key names the lock of one settings file, so programs with different
// TBC_GUI_CONFIG run side by side.
func key(settingsFile string) string {
	h := fnv.New64a()
	h.Write([]byte(settingsFile))
	return fmt.Sprintf("tbc-gui-%016x", h.Sum64())
}

// Acquire returns true for the first copy, which then receives a value on
// show every time another copy is started. For a later copy it asks the
// first one to show itself and returns false.
func Acquire(settingsFile string) (first bool, show <-chan struct{}) {
	return acquire(key(settingsFile))
}
