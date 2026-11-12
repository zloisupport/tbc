package terabox

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func testFileProgress(total int64) *fileProgress {
	p := newDownloadProgress(io.Discard, "downloading")
	return p.startFile("test", total)
}

func TestDownloadProgressRendersStatus(t *testing.T) {
	var buf bytes.Buffer
	p := &downloadProgress{screen: &ansiScreen{out: &buf}, started: time.Now()}

	fp := p.startFile("/remote/path/file.bin", 2048)
	fp.add(1024)
	if line := fp.line(0); !strings.Contains(line, "file.bin") || !strings.Contains(line, "50.0%") {
		t.Errorf("per-file status line is missing name or percentage: %q", line)
	}
	fp.finish(true)
	p.clear()

	out := buf.String()
	if !strings.Contains(out, "Downloaded 1 file(s)") {
		t.Errorf("status line does not mention completed files: %q", out)
	}
	if !strings.Contains(out, "\033[") {
		t.Errorf("progress block is not redrawn/cleared with cursor movement: %q", out)
	}
}

func TestParseAPIError(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"error body", `{"errno":400141,"errmsg":"need verify"}`, true},
		{"success body", `{"errno":0,"errmsg":""}`, false},
		{"plain file", "hello world", false},
		{"truncated json", `{"errno":400141`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseAPIError([]byte(tc.body)) != nil
			if got != tc.want {
				t.Errorf("parseAPIError(%q) detected=%v, want %v", tc.body, got, tc.want)
			}
		})
	}
}

func TestDownloadRangeOnceWritesRequestedRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Range"); got != "bytes=5-9" {
			t.Errorf("Range header = %q, want bytes=5-9", got)
		}
		w.Header().Set("Content-Range", "bytes 5-9/10")
		w.WriteHeader(http.StatusPartialContent)
		w.Write([]byte("FGHIJ"))
	}))
	defer server.Close()

	file, err := os.CreateTemp(t.TempDir(), "range")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := file.Truncate(10); err != nil {
		t.Fatal(err)
	}

	c := &Client{}
	_, err = c.downloadRangeOnce(context.Background(), server.Client(), &DownloadLink{Dlink: server.URL}, file, 5, 9, 10, testFileProgress(10))
	if err != nil {
		t.Fatalf("downloadRangeOnce failed: %v", err)
	}

	data, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(data), "\x00\x00\x00\x00\x00FGHIJ"; got != want {
		t.Errorf("file content = %q, want %q", got, want)
	}
}

func TestDownloadRangeOnceRejectsAPIErrorBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"errno":400141,"errmsg":"need verify"}`))
	}))
	defer server.Close()

	file, err := os.CreateTemp(t.TempDir(), "err")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	c := &Client{}
	_, err = c.downloadRangeOnce(context.Background(), server.Client(), &DownloadLink{Dlink: server.URL}, file, 0, 543, 544, testFileProgress(544))
	if err == nil {
		t.Fatal("expected an error for a JSON error body")
	}
	if !strings.Contains(err.Error(), "need verify") {
		t.Errorf("error = %q, want it to mention the server message", err)
	}
	info, statErr := file.Stat()
	if statErr != nil {
		t.Fatal(statErr)
	}
	if info.Size() != 0 {
		t.Errorf("error body was written to the file (%d bytes)", info.Size())
	}
}

func TestDownloadRangeOnceRejectsShortBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusPartialContent)
		// Flush to force chunked encoding so Content-Length is unknown.
		w.(http.Flusher).Flush()
		w.Write([]byte("short"))
	}))
	defer server.Close()

	file, err := os.CreateTemp(t.TempDir(), "short")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	c := &Client{}
	_, err = c.downloadRangeOnce(context.Background(), server.Client(), &DownloadLink{Dlink: server.URL}, file, 0, 9, 10, testFileProgress(10))
	if err == nil {
		t.Fatal("expected an error for a short response")
	}
	if !strings.Contains(err.Error(), "short response") {
		t.Errorf("error = %q, want a short response error", err)
	}
}
