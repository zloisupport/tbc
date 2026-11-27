package ui

import (
	"reflect"
	"testing"
)

func TestBreadcrumbParts(t *testing.T) {
	names, paths := breadcrumbParts("/Documents/Photos 2026/")
	if want := []string{"Мой диск", "Documents", "Photos 2026"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
	if want := []string{"/", "/Documents", "/Documents/Photos 2026"}; !reflect.DeepEqual(paths, want) {
		t.Errorf("paths = %q, want %q", paths, want)
	}
	names, paths = breadcrumbParts("/")
	if len(names) != 1 || paths[0] != "/" {
		t.Errorf("root = %q, %q", names, paths)
	}
}

func TestNavBarHistoryButtons(t *testing.T) {
	s := newDriveTestState(t)
	if !s.backButton.Disabled() || !s.forwardButton.Disabled() || !s.recentButton.Disabled() {
		t.Error("history buttons must start disabled")
	}
	s.back = []string{"/"}
	s.showFolder("/Documents", s.items)
	if s.backButton.Disabled() || s.recentButton.Disabled() || !s.forwardButton.Disabled() {
		t.Error("back and ▾ must be enabled after opening a folder")
	}
	// ⌂ Мой диск ▸ Documents ▸
	if got := len(s.breadcrumb.Objects); got != 4 {
		t.Errorf("breadcrumb has %d parts, want 4", got)
	}
}
