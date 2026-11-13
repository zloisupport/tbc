package terabox

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rc4"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
	"tbc/internal/util"
	"time"

	"github.com/mattn/go-runewidth"
	"golang.org/x/sync/errgroup"
)

type DownloadOptions struct {
	DownloadChunkSize int64
	MaxConcurrency    int64
	MaxParallelFiles  int
	OnProgress        func(DownloadProgress)
}

type DownloadProgress struct {
	RemotePath      string
	BytesDownloaded int64
	TotalBytes      int64
	Finished        bool
	Succeeded       bool
}

type homeInfo struct {
	Errno  int    `json:"errno"`
	Errmsg string `json:"errmsg"`
	Data   struct {
		Username  string `json:"username"`
		Uk        string `json:"uk"`
		Sign1     string `json:"sign1"`
		Timestamp int    `json:"timestamp"`
		Sign3     string `json:"sign3"`
	} `json:"data"`
}

type downloadInfo struct {
	Errno int `json:"errno"`
	Dlink []struct {
		FsID  string `json:"fs_id"`
		Dlink string `json:"dlink"`
	} `json:"dlink"`
	FileInfo struct {
		Size     int    `json:"size"`
		Filename string `json:"filename"`
	} `json:"file_info"`
}

type DownloadLink struct {
	Dlink    string
	FileName string
	FileSize int
}

func (c *Client) getHomeInfo() (*homeInfo, error) {
	body, err := util.GetResponse(c.client.R().
		SetQueryParams(map[string]string{
			"app_id":  appId,
			"jsToken": c.jsToken,
		}).
		Get("/api/home/info"))
	if err != nil {
		return nil, fmt.Errorf("failed to get list: %w", err)
	}

	var info homeInfo
	json.Unmarshal(body, &info)

	return &info, nil
}

// homeInfoTTL is how long the signing material is reused. It is scoped to a
// single process run, where it saves one API round trip per downloaded file.
const homeInfoTTL = 5 * time.Minute

// getHomeInfoCached returns cached signing material unless force is set. A
// forced call re-reads it, which helps recover from rejected download links.
func (c *Client) getHomeInfoCached(force bool) (*homeInfo, error) {
	c.homeMu.Lock()
	defer c.homeMu.Unlock()

	if !force && c.home != nil && time.Since(c.homeAt) < homeInfoTTL {
		return c.home, nil
	}

	info, err := c.getHomeInfo()
	if err != nil {
		return nil, err
	}
	c.home = info
	c.homeAt = time.Now()
	return info, nil
}

func (c *Client) GetDownloadLink(remotePath string) (*DownloadLink, error) {
	return c.getDownloadLink(remotePath, 0, false)
}

// getDownloadLink resolves a remote path to a direct CDN link. When fileId is
// known (the caller already listed the directory), the extra /api/list request
// is skipped.
func (c *Client) getDownloadLink(remotePath string, fileId uint64, forceRefresh bool) (*DownloadLink, error) {
	remotePath = util.GetAbsPath(c.cwd, remotePath)
	if remotePath == "/" {
		return nil, fmt.Errorf("cannot download root directory")
	}

	info, err := c.getHomeInfoCached(forceRefresh)
	if err != nil {
		return nil, err
	}

	sign1 := info.Data.Sign1
	sign3 := info.Data.Sign3

	// calculate RC4 (plaintext: sign1, key: sign3)
	cipher, _ := rc4.NewCipher([]byte(sign3))
	sign1Bytes := []byte(sign1)
	ct := make([]byte, len(sign1Bytes))
	cipher.XORKeyStream(ct, sign1Bytes)

	sign := base64.StdEncoding.EncodeToString(ct)

	if fileId == 0 {
		files, err := c.List(ListOptions{RemoteDir: path.Dir(remotePath)})
		if err != nil {
			return nil, err
		}

		util.Debugf("resolving %s: %d entries in %s", remotePath, len(files), path.Dir(remotePath))

		if len(files) == 0 {
			return nil, fmt.Errorf("no files found")
		}

		found := false
		for _, file := range files {
			if path.Base(file.Name) == path.Base(remotePath) {
				fileId = file.FileId
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("file not found: %s", path.Base(remotePath))
		}
		util.Debugf("resolved %s to fid %d", remotePath, fileId)
	}

	body, err := util.GetResponse(c.client.R().
		SetQueryParams(map[string]string{
			"app_id":     appId,
			"jsToken":    c.jsToken,
			"bdstoken":   c.bdsToken,
			"need_speed": "0",
			"fidlist":    fmt.Sprintf("[%d]", fileId),
			"type":       "dlink",
			"vip":        "2",
			"sign":       sign,
			"timestamp":  fmt.Sprintf("%d", info.Data.Timestamp),
		}).
		Get("/api/download"))

	var dInfo downloadInfo
	json.Unmarshal(body, &dInfo)
	util.Debugf("download response for %s: %s", remotePath, truncate(string(body), 1000))

	if dInfo.Errno != 0 {
		return nil, fmt.Errorf("failed to get download link (errno: %d)", dInfo.Errno)
	}

	if len(dInfo.Dlink) == 0 {
		return nil, fmt.Errorf("no download link found in response")
	}

	fileSize := dInfo.FileInfo.Size
	fileName := dInfo.FileInfo.Filename

	return &DownloadLink{
		Dlink:    dInfo.Dlink[0].Dlink,
		FileSize: fileSize,
		FileName: fileName,
	}, nil
}

// fetchDownloadLink obtains a direct link, retrying transient API failures.
func (c *Client) fetchDownloadLink(ctx context.Context, remotePath string, fileId uint64) (*DownloadLink, error) {
	var lastErr error
	for attempt := 0; attempt < linkMaxAttempts; attempt++ {
		if attempt > 0 {
			delay := downloadRetryDelay * time.Duration(1<<uint(attempt-1))
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		link, err := c.getDownloadLink(remotePath, fileId, attempt > 0)
		if err == nil {
			return link, nil
		}
		lastErr = err
		util.Debugf("failed to get download link for %s (attempt %d/%d): %v",
			remotePath, attempt+1, linkMaxAttempts, err)
	}
	return nil, lastErr
}

type offsetWriter struct {
	file   *os.File
	offset int64
}

func (w *offsetWriter) Write(p []byte) (n int, err error) {
	n, err = w.file.WriteAt(p, w.offset)
	w.offset += int64(n)
	return
}

type progressWriter struct {
	writer io.Writer
	file   *fileProgress
}

func (w *progressWriter) Write(p []byte) (n int, err error) {
	n, err = w.writer.Write(p)
	if n > 0 {
		w.file.add(int64(n))
	}
	return
}

// fileProgress tracks one file inside downloadProgress.
type fileProgress struct {
	parent  *downloadProgress
	label   string
	path    string
	total   int64
	written int64
	started time.Time
}

// progressScreen owns the terminal region where the progress block is drawn.
// Windows consoles do not understand ANSI escape sequences by default, so the
// platform-specific implementation uses Win32 calls there.
type progressScreen interface {
	// draw replaces the previously drawn block with text. Every line in text
	// must end with a CRLF so the cursor stays at the start of a line.
	draw(text string, lines int)
	// clear erases the block and leaves the cursor at its first line.
	clear()
	// width returns the usable line width, or 0 when it is unknown.
	width() int
}

// ansiScreen redraws the block with escape sequences. It is used on POSIX
// terminals and as a fallback on Windows pseudo terminals.
type ansiScreen struct {
	out   io.Writer
	lines int
}

func (s *ansiScreen) draw(text string, lines int) {
	s.erase()
	io.WriteString(s.out, "\r")
	io.WriteString(s.out, text)
	s.lines = lines
}

func (s *ansiScreen) clear() {
	s.erase()
}

func (s *ansiScreen) width() int { return 0 }

func (s *ansiScreen) erase() {
	if s.lines > 0 {
		fmt.Fprintf(s.out, "\033[%dA\033[J", s.lines)
	}
	s.lines = 0
}

// downloadProgress draws one line per active file plus a summary line. The
// block is redrawn in place and stays silent when the output is not a terminal.
type downloadProgress struct {
	mu         sync.Mutex
	screen     progressScreen
	onProgress func(DownloadProgress)
	// verb is the past-tense action shown in the summary line ("Downloaded",
	// "Uploaded").
	verb string

	active       []*fileProgress
	done         int
	failed       int
	bytes        int64
	started      time.Time
	last         time.Time
	lastCallback time.Time
}

func newDownloadProgress(out io.Writer, verb string, callbacks ...func(DownloadProgress)) *downloadProgress {
	p := &downloadProgress{started: time.Now(), verb: verb}
	if len(callbacks) > 0 {
		p.onProgress = callbacks[0]
	}
	// Debug logs would interleave with the redrawn block.
	if os.Getenv(util.DebugEnvName) != "" {
		return p
	}
	p.screen = newProgressScreen(out)
	return p
}

func (p *downloadProgress) startFile(label string, total int64) *fileProgress {
	return p.startFilePath(label, label, total)
}

func (p *downloadProgress) startFilePath(label, progressPath string, total int64) *fileProgress {
	f := &fileProgress{parent: p, label: label, path: progressPath, total: total, started: time.Now()}
	p.mu.Lock()
	p.active = append(p.active, f)
	p.renderLocked()
	p.mu.Unlock()
	p.notify(DownloadProgress{RemotePath: progressPath, TotalBytes: total})
	return f
}

func (f *fileProgress) add(n int64) {
	if n == 0 {
		return
	}
	p := f.parent
	p.mu.Lock()
	f.written += n
	p.bytes += n
	notify := time.Since(p.lastCallback) >= 100*time.Millisecond
	if notify {
		p.lastCallback = time.Now()
	}
	if time.Since(p.last) >= 100*time.Millisecond {
		p.renderLocked()
	}
	event := DownloadProgress{RemotePath: f.path, BytesDownloaded: f.written, TotalBytes: f.total}
	p.mu.Unlock()
	if notify {
		p.notify(event)
	}
}

func (f *fileProgress) finish(ok bool) {
	p := f.parent
	p.mu.Lock()
	for i, active := range p.active {
		if active == f {
			p.active = append(p.active[:i], p.active[i+1:]...)
			break
		}
	}
	p.done++
	if !ok {
		p.failed++
	}
	p.renderLocked()
	p.mu.Unlock()
	p.notify(DownloadProgress{
		RemotePath:      f.path,
		BytesDownloaded: f.written,
		TotalBytes:      f.total,
		Finished:        true,
		Succeeded:       ok,
	})
}

func (p *downloadProgress) notify(progress DownloadProgress) {
	if p.onProgress != nil {
		p.onProgress(progress)
	}
}

func (p *downloadProgress) clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.screen != nil {
		p.screen.clear()
	}
}

func (p *downloadProgress) renderLocked() {
	if p.screen == nil {
		return
	}

	// Keep one column free so a full line never wraps.
	width := 0
	if w := p.screen.width(); w > 2 {
		width = w - 1
	}

	var b strings.Builder
	lines := 0
	for _, f := range p.active {
		b.WriteString(clipLine(f.line(width), width))
		b.WriteString("\r\n")
		lines++
	}

	speed := int64(0)
	if elapsed := time.Since(p.started); elapsed > 0 {
		speed = int64(float64(p.bytes) / elapsed.Seconds())
	}
	var summary strings.Builder
	fmt.Fprintf(&summary, "%s %d file(s), %sB, %sB/s", p.verb, p.done, util.ByteCountSI(p.bytes), util.ByteCountSI(speed))
	if len(p.active) > 0 {
		fmt.Fprintf(&summary, " (%d active)", len(p.active))
	}
	if p.failed > 0 {
		fmt.Fprintf(&summary, ", %d failed", p.failed)
	}
	b.WriteString(clipLine(summary.String(), width))
	b.WriteString("\r\n")
	lines++

	p.screen.draw(b.String(), lines)
	p.last = time.Now()
}

// clipLine trims a rendered line to the terminal width.
func clipLine(s string, width int) string {
	if width <= 0 || runewidth.StringWidth(s) <= width {
		return s
	}
	return runewidth.Truncate(s, width, "...")
}

func (f *fileProgress) line(width int) string {
	pct := 100.0
	if f.total > 0 {
		pct = float64(f.written) * 100 / float64(f.total)
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}

	speed := int64(0)
	if elapsed := time.Since(f.started); elapsed > 0 {
		speed = int64(float64(f.written) / elapsed.Seconds())
	}

	const barWidth = 16
	tail := fmt.Sprintf(" [%s] %5.1f%% %s/%s %s/s",
		renderBar(pct, barWidth),
		pct,
		util.ByteCountSI(f.written)+"B",
		util.ByteCountSI(f.total)+"B",
		util.ByteCountSI(speed)+"B",
	)

	labelWidth := 28
	if width > 0 {
		if available := width - runewidth.StringWidth(tail); available < labelWidth {
			labelWidth = available
		}
	}
	if labelWidth < 8 {
		labelWidth = 8
	}

	label := clipName(path.Base(f.label), labelWidth)
	if pad := labelWidth - runewidth.StringWidth(label); pad > 0 {
		label += strings.Repeat(" ", pad)
	}

	return label + tail
}

// clipName shortens a file name from the left: the end of a name (extension,
// version suffix) identifies a file better than its beginning.
func clipName(name string, width int) string {
	if width <= 0 || runewidth.StringWidth(name) <= width {
		return name
	}
	runes := []rune(name)
	for len(runes) > 0 && runewidth.StringWidth("..."+string(runes)) > width {
		runes = runes[1:]
	}
	if len(runes) == 0 {
		return runewidth.Truncate(name, width, "")
	}
	return "..." + string(runes)
}

func renderBar(pct float64, width int) string {
	filled := int(float64(width) * pct / 100)
	if filled < 0 {
		filled = 0
	}
	if filled > width {
		filled = width
	}
	switch {
	case filled == 0:
		return strings.Repeat(" ", width)
	case filled >= width:
		return strings.Repeat("=", width)
	default:
		return strings.Repeat("=", filled-1) + ">" + strings.Repeat(" ", width-filled)
	}
}

type DownloadFile struct {
	RemotePath string
	LocalDir   string
	// FileId is the remote fs_id when the caller already knows it. It lets the
	// downloader skip an extra directory listing per file.
	FileId uint64
}

const (
	// downloadMaxAttempts is the number of tries per chunk (including the
	// first one). CDN connections are dropped and rate limited fairly often,
	// so retrying is cheaper than failing a whole directory download.
	downloadMaxAttempts = 5
	downloadRetryDelay  = 500 * time.Millisecond
	// linkMaxAttempts is the number of tries for the /api/download request
	// that resolves a file to a direct CDN link.
	linkMaxAttempts = 3
	// downloadMaxErrorBody caps how much of a response is inspected when
	// looking for a JSON error instead of file content.
	downloadMaxErrorBody = 64 * 1024
	// downloadParallelFiles is how many files are transferred at once. Each
	// file needs its own API request and CDN connection, so doing several in
	// parallel hides the per-request latency.
	downloadParallelFiles = 4
	// minDownloadChunkSize avoids splitting small files into many tiny
	// ranged requests.
	minDownloadChunkSize = 1 << 20
)

// serverAPIError is an error payload returned by TeraBox. The CDN can send it
// with a successful HTTP status, so it must be detected before the body is
// written to disk.
type serverAPIError struct {
	Errno  int    `json:"errno"`
	Errmsg string `json:"errmsg"`
}

func (e *serverAPIError) Error() string {
	if e.Errmsg == "" {
		return fmt.Sprintf("server returned error %d", e.Errno)
	}
	return fmt.Sprintf("server returned error %d: %s", e.Errno, e.Errmsg)
}

// parseAPIError reports a TeraBox error object found at the start of a body.
func parseAPIError(body []byte) *serverAPIError {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil
	}
	var apiErr serverAPIError
	if err := json.Unmarshal(trimmed, &apiErr); err != nil {
		return nil
	}
	if apiErr.Errno == 0 {
		return nil
	}
	return &apiErr
}

// linkRefresher shares one file's download link between chunk workers and can
// replace it when the CDN rejects it (for example errno 400141 "need verify").
type linkRefresher struct {
	mu         sync.Mutex
	client     *Client
	remotePath string
	fileId     uint64
	link       *DownloadLink
}

func (r *linkRefresher) current() *DownloadLink {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.link
}

func (r *linkRefresher) refresh(failed *DownloadLink) (*DownloadLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.link != failed {
		// Another worker has already refreshed the link.
		return r.link, nil
	}
	link, err := r.client.getDownloadLink(r.remotePath, r.fileId, true)
	if err != nil {
		return nil, err
	}
	r.link = link
	return link, nil
}

func (c *Client) Download(ctx context.Context, downloadFiles []DownloadFile, receiver <-chan DownloadFile, opts *DownloadOptions) error {
	if downloadFiles == nil && receiver == nil {
		return fmt.Errorf("must specify one of downloadFiles or receiver")
	}

	defer log.SetOutput(os.Stderr)
	log.SetOutput(io.Discard)

	downloadChunkSize := opts.DownloadChunkSize
	if downloadChunkSize <= 0 {
		downloadChunkSize = 50 * 1024 * 1024
	}
	downloadConcurrency := opts.MaxConcurrency
	if downloadConcurrency <= 0 {
		downloadConcurrency = 5
	}

	recvChan := receiver
	if recvChan == nil {
		listChan := make(chan DownloadFile, len(downloadFiles))
		for _, downloadFile := range downloadFiles {
			listChan <- downloadFile
		}
		close(listChan)
		recvChan = listChan
	}

	// Reuse connections: a fresh TLS handshake per file costs about a second
	// on some routes and would dominate directory downloads. Errors from a
	// stale pooled connection are handled by the chunk retry logic.
	httpClient := &http.Client{
		Transport: &http.Transport{
			Proxy:               http.ProxyFromEnvironment,
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	progress := newDownloadProgress(os.Stderr, "Downloaded", opts.OnProgress)

	started := time.Now()
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		fileCnt   int
		totalSize int64
		failed    []string
	)

	maxParallelFiles := opts.MaxParallelFiles
	if maxParallelFiles <= 0 {
		maxParallelFiles = downloadParallelFiles
	}
	sem := make(chan struct{}, maxParallelFiles)
	for downloadFile := range recvChan {
		downloadFile := downloadFile
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			size, err := c.downloadOne(ctx, httpClient, downloadFile, downloadChunkSize, downloadConcurrency, progress)

			mu.Lock()
			defer mu.Unlock()
			fileCnt++
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				// A single broken file must not abort a whole directory
				// download; collect it and report everything at the end.
				failed = append(failed, fmt.Sprintf("%s: %v", downloadFile.RemotePath, err))
				return
			}
			totalSize += size
		}()
	}
	wg.Wait()
	progress.clear()

	if ctx.Err() != nil {
		return ctx.Err()
	}

	elapsed := time.Since(started).Round(100 * time.Millisecond)
	if fileCnt > 0 {
		fmt.Printf("Downloaded %d of %d file(s), %sB in %s\n",
			fileCnt-len(failed), fileCnt, util.ByteCountSI(totalSize), elapsed)
	}

	if len(failed) > 0 {
		fmt.Fprintf(os.Stderr, "Failed to download %d file(s):\n", len(failed))
		for _, f := range failed {
			fmt.Fprintf(os.Stderr, "  %s\n", f)
		}
		return fmt.Errorf("%d file(s) failed to download", len(failed))
	}
	return nil
}

func (c *Client) downloadOne(
	ctx context.Context,
	httpClient *http.Client,
	downloadFile DownloadFile,
	downloadChunkSize int64,
	downloadConcurrency int64,
	progress *downloadProgress,
) (int64, error) {
	remotePath := downloadFile.RemotePath
	outputDir := downloadFile.LocalDir

	util.Debugf("downloading %s", remotePath)
	dLink, err := c.fetchDownloadLink(ctx, remotePath, downloadFile.FileId)
	if err != nil {
		return 0, err
	}

	dirInfo, err := os.Stat(outputDir)
	if err != nil {
		return 0, err
	}
	if !dirInfo.IsDir() {
		return 0, fmt.Errorf("Specified output directory is not a directory")
	}

	fileSize := int64(dLink.FileSize)
	fileName := dLink.FileName
	outputPath := path.Join(outputDir, fileName)

	// Download into a temporary file so an interrupted transfer never leaves
	// a truncated file that looks complete.
	partPath := outputPath + ".tbcpart"
	file, err := os.Create(partPath)
	if err != nil {
		return 0, err
	}
	success := false
	defer func() {
		file.Close()
		if !success {
			os.Remove(partPath)
		}
	}()

	fp := progress.startFile(remotePath, fileSize)
	ok := false
	defer func() { fp.finish(ok) }()

	// Split the file into up to downloadConcurrency ranges so several
	// connections work on it at once, even for a few-megabyte file.
	numChunks := int64(1)
	chunkSize := fileSize
	if downloadConcurrency > 1 && fileSize > minDownloadChunkSize {
		chunkSize = (fileSize + downloadConcurrency - 1) / downloadConcurrency
		if chunkSize < minDownloadChunkSize {
			chunkSize = minDownloadChunkSize
		}
		if downloadChunkSize > 0 && chunkSize > downloadChunkSize {
			chunkSize = downloadChunkSize
		}
		numChunks = (fileSize + chunkSize - 1) / chunkSize
	}
	if numChunks > 1 {
		if err := file.Truncate(fileSize); err != nil {
			return 0, err
		}
	}
	if chunkSize < 1 {
		chunkSize = 1
	}

	refresher := &linkRefresher{
		client:     c,
		remotePath: remotePath,
		fileId:     downloadFile.FileId,
		link:       dLink,
	}

	sem := make(chan struct{}, downloadConcurrency)
	g, gctx := errgroup.WithContext(ctx)

	for start := int64(0); start < fileSize; start += chunkSize {
		start := start
		end := start + chunkSize - 1
		if end >= fileSize {
			end = fileSize - 1
		}

		sem <- struct{}{}
		g.Go(func() error {
			defer func() { <-sem }()
			return c.downloadRange(gctx, httpClient, refresher, file, start, end, fileSize, fp)
		})
	}

	if err := g.Wait(); err != nil {
		return 0, err
	}

	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	if info.Size() != fileSize {
		return 0, fmt.Errorf("downloaded size %d does not match remote size %d", info.Size(), fileSize)
	}

	if err := file.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(partPath, outputPath); err != nil {
		return 0, err
	}
	success = true
	ok = true
	return fileSize, nil
}

// downloadRange downloads one byte range, retrying dropped connections and
// rejected download links with exponential backoff.
func (c *Client) downloadRange(
	ctx context.Context,
	httpClient *http.Client,
	refresher *linkRefresher,
	file *os.File,
	start, end, fileSize int64,
	fp *fileProgress,
) error {
	var lastErr error

	for attempt := 0; attempt < downloadMaxAttempts; attempt++ {
		if attempt > 0 {
			delay := downloadRetryDelay * time.Duration(1<<uint(attempt-1))
			util.Debugf("retry %d/%d for bytes %d-%d after %v: %v",
				attempt, downloadMaxAttempts-1, start, end, delay, lastErr)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}

		link := refresher.current()
		written, err := c.downloadRangeOnce(ctx, httpClient, link, file, start, end, fileSize, fp)
		if err == nil {
			return nil
		}
		lastErr = err

		// Retried bytes are downloaded again; do not count them twice.
		if written > 0 {
			fp.add(-written)
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		// Re-issue the link before retrying: the CDN may have rejected it
		// ("need verify") or it may have expired.
		if _, rerr := refresher.refresh(link); rerr != nil {
			util.Debugf("failed to refresh download link for %s: %v", refresher.remotePath, rerr)
		} else {
			util.Debugf("refreshed download link for %s", refresher.remotePath)
		}
	}

	return fmt.Errorf("bytes %d-%d: %w", start, end, lastErr)
}

func (c *Client) downloadRangeOnce(
	ctx context.Context,
	httpClient *http.Client,
	link *DownloadLink,
	file *os.File,
	start, end, fileSize int64,
	fp *fileProgress,
) (int64, error) {
	expected := end - start + 1
	wholeFile := start == 0 && end == fileSize-1

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.Dlink, nil)
	if err != nil {
		return 0, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", c.baseURL)
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("sending request: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK:
		if !wholeFile {
			// The CDN ignored Range. Its body should be the whole file,
			// which we can skip through below, but a different size means an
			// error page, so refuse to write it at the wrong offset.
			if resp.ContentLength >= 0 && resp.ContentLength != fileSize {
				return 0, fmt.Errorf("unexpected response size %d for bytes %d-%d (want %d), status 200",
					resp.ContentLength, start, end, expected)
			}
		}
	default:
		return 0, fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}

	reader := bufio.NewReaderSize(resp.Body, downloadMaxErrorBody)
	if apiErr := readAPIError(resp, reader, expected); apiErr != nil {
		return 0, apiErr
	}

	if resp.StatusCode == http.StatusPartialContent {
		if resp.ContentLength >= 0 && resp.ContentLength != expected {
			return 0, fmt.Errorf("unexpected content length %d, want %d", resp.ContentLength, expected)
		}
		if contentRange := resp.Header.Get("Content-Range"); contentRange != "" {
			var gotStart, gotEnd, total int64
			if _, err := fmt.Sscanf(contentRange, "bytes %d-%d/%d", &gotStart, &gotEnd, &total); err == nil {
				if gotStart != start || gotEnd != end {
					return 0, fmt.Errorf("server returned range %d-%d, want %d-%d", gotStart, gotEnd, start, end)
				}
			}
		}
	}

	if resp.StatusCode == http.StatusOK && !wholeFile && start > 0 {
		// Range was ignored and the whole file was sent; discard the bytes
		// that belong to earlier chunks.
		if _, err := io.CopyN(io.Discard, reader, start); err != nil {
			return 0, fmt.Errorf("skipping %d bytes: %w", start, err)
		}
	}

	pw := &progressWriter{
		writer: &offsetWriter{file: file, offset: start},
		file:   fp,
	}

	written, err := io.CopyN(pw, reader, expected)
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return written, fmt.Errorf("short response: got %d of %d bytes", written, expected)
		}
		return written, fmt.Errorf("writing response: %w", err)
	}

	return written, nil
}

// readAPIError inspects the start of a body for a TeraBox JSON error. The CDN
// sometimes replies with HTTP 200/206 and a body such as
// {"errno":400141,"errmsg":"need verify"} instead of file content.
func readAPIError(resp *http.Response, reader *bufio.Reader, expected int64) error {
	probe, _ := reader.Peek(512)
	trimmed := bytes.TrimSpace(probe)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil
	}

	// Error objects are tiny; make sure a complete one was peeked so the
	// errno/errmsg pair can be parsed.
	if resp.ContentLength > int64(len(probe)) && resp.ContentLength <= downloadMaxErrorBody {
		if full, _ := reader.Peek(int(resp.ContentLength)); len(full) > len(probe) {
			probe = full
		}
	}

	apiErr := parseAPIError(probe)
	if apiErr == nil {
		return nil
	}

	// A real JSON file may legitimately contain an "errno" field. Only treat
	// the body as an error when its size does not match the requested data or
	// when the server explicitly labels it as JSON.
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(contentType, "json") ||
		(resp.ContentLength >= 0 && resp.ContentLength != expected) {
		return apiErr
	}
	return nil
}
