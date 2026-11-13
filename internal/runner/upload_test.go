package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPlanUploadExpandsFolders(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "album")
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "b.bin"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	top := filepath.Join(dir, "top.txt")
	if err := os.WriteFile(top, []byte("xy"), 0o644); err != nil {
		t.Fatal(err)
	}

	planned, err := PlanUpload(context.Background(), []string{root, top}, "/remote")
	if err != nil {
		t.Fatalf("PlanUpload failed: %v", err)
	}
	if len(planned) != 3 {
		t.Fatalf("planned %d files, want 3", len(planned))
	}

	byName := make(map[string]PlannedUpload, len(planned))
	for _, item := range planned {
		byName[item.FileName] = item
	}
	for name, want := range map[string]struct {
		remoteDir string
		size      int64
	}{
		"a.txt":   {"/remote/album", 3},
		"b.bin":   {"/remote/album/sub", 5},
		"top.txt": {"/remote", 2},
	} {
		item, ok := byName[name]
		if !ok {
			t.Fatalf("planned upload is missing %q: %#v", name, planned)
		}
		if item.RemoteDir != want.remoteDir || item.Size != want.size {
			t.Errorf("%s = remote %q size %d, want remote %q size %d",
				name, item.RemoteDir, item.Size, want.remoteDir, want.size)
		}
	}
}

func TestPlanUploadCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := PlanUpload(ctx, []string{t.TempDir()}, "/remote"); !errors.Is(err, context.Canceled) {
		t.Fatalf("PlanUpload error = %v, want context.Canceled", err)
	}
}
