package terabox

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"tbc/internal/util"
	"time"

	"github.com/tidwall/gjson"
)

type UploadOptions struct {
	// MaxConcurrency is the number of chunks uploaded in parallel.
	MaxConcurrency int64
	// SequentialFiles waits for each file before starting the next one.
	SequentialFiles bool
	// ShouldUpload is checked before each file starts and can skip pending files.
	ShouldUpload func(UploadFile) bool
	// OnProgress receives per-file upload progress updates.
	OnProgress func(DownloadProgress)
}

// pcsSliceSize returns the slice size the PCS server uses for a file of the
// given size. Files must be split into slices of exactly this size (the last
// slice may be smaller); the server rejects any other splitting with
// "Size of superfile2 first part should not be smaller than slice size"
// or "param err" when creating the file.
func pcsSliceSize(fileSize int64) (int64, error) {
	const mib = int64(1) << 20
	switch {
	case fileSize <= 4<<30:
		return 4 * mib, nil
	case fileSize <= 8<<30:
		return 8 * mib, nil
	case fileSize <= 16<<30:
		return 16 * mib, nil
	case fileSize <= 32<<30:
		return 32 * mib, nil
	case fileSize <= 64<<30:
		return 64 * mib, nil
	case fileSize <= 128<<30:
		return 128 * mib, nil
	}
	return 0, fmt.Errorf("file is too large for TeraBox (maximum 128 GiB)")
}

type filePiece struct {
	Hash      string
	Seek      int64
	PieceSize int64
}

type preCreateResult struct {
	FilePieces []*filePiece
	BlockList  string
	UploadId   string
	FileSize   int64
}

type uploadInfo struct {
	Index         int
	LocalFilePath string
	TargetPath    string
	FilePiece     *filePiece
	UploadId      string
	SenderChan    chan<- uploadResult
	// Progress is the file-level progress line this piece reports into.
	Progress *fileProgress
}

type uploadResult struct {
	Index    int
	UploadId string
	MD5      string
	Error    error
}

func (c *Client) preCreate(ctx context.Context, localPath, destination string) (*preCreateResult, error) {
	// obtain file info
	fileInfo, err := os.Stat(localPath)
	if err != nil {
		return nil, fmt.Errorf("error getting file info: %v", err)
	}
	fileSize := fileInfo.Size()
	filename := filepath.Base(localPath)

	remotePath := filepath.Join("/", destination, filename)

	chunkSize, err := pcsSliceSize(fileSize)
	if err != nil {
		return nil, err
	}

	var filePieces []*filePiece

	numChunks := (fileSize + chunkSize - 1) / chunkSize
	if numChunks == 0 {
		numChunks = 1
	}
	filePieces = make([]*filePiece, numChunks)
	blockList := make([]string, numChunks)

	for i := int64(0); i < numChunks; i++ {
		hashByte := md5.Sum(fmt.Appendf(nil, "%s_%03d", localPath, i))
		hashStr := hex.EncodeToString(hashByte[:])
		seek := chunkSize * i
		size := int64(math.Min(float64(fileSize-seek), float64(chunkSize)))

		filePieces[i] = &filePiece{
			Hash:      hashStr,
			Seek:      seek,
			PieceSize: size,
		}
		blockList[i] = hashStr
	}

	blockListJSON, err := json.Marshal(blockList)
	if err != nil {
		return nil, fmt.Errorf("error marshaling block list: %v", err)
	}
	blockListJSONstr := string(blockListJSON)

	body, err := util.GetResponse(c.client.R().
		SetContext(ctx).
		SetQueryParams(map[string]string{
			"app_id":  appId,
			"jsToken": c.jsToken,
		}).
		SetFormData(map[string]string{
			"path":        remotePath,
			"autoinit":    "1",
			"target_path": "/", // current working directory
			"block_list":  blockListJSONstr,
			"size":        fmt.Sprintf("%d", fileSize),
		}).
		Post("/api/precreate"))

	if err != nil {
		return nil, fmt.Errorf("failed to get precreate response: %w", err)
	}
	util.Debugf("precreate response: %s", truncate(string(body), 2000))

	if errno := gjson.GetBytes(body, "errno").Int(); errno != 0 {
		return nil, fmt.Errorf("precreate failed with errno: %d", errno)
	}

	uploadId := gjson.GetBytes(body, "uploadid").String()
	if uploadId == "" {
		return nil, fmt.Errorf("Error getting uploadId: %v", err)
	}

	return &preCreateResult{
		FilePieces: filePieces,
		BlockList:  blockListJSONstr,
		UploadId:   uploadId,
		FileSize:   fileSize,
	}, nil
}

func calcContentLength(fileSize int64, fileName string) int64 {
	var buf bytes.Buffer
	multipartWriter := multipart.NewWriter(&buf)
	multipartWriter.CreateFormFile("file", fileName)
	multipartWriter.Close()
	return int64(buf.Len()) + fileSize
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// uploadEndpoint returns the PCS upload host for this TeraBox frontend.
// www uses c-all.<domain>, other frontends prefix it with their region
// (e.g. dm-c-all.terabox.com for dm.terabox.com).
func (c *Client) uploadEndpoint() string {
	prefix := c.region
	if prefix == "" {
		if parts := strings.Split(c.host, "."); len(parts) > 2 && parts[0] != "www" {
			prefix = parts[0]
		}
	}
	if prefix == "" || prefix == "www" {
		prefix = ""
	} else {
		prefix += "-"
	}
	return fmt.Sprintf("https://%sc-all.%s/rest/2.0/pcs/superfile2", prefix, c.domain)
}

// progressReader counts the bytes read from a piece into the file's progress.
type progressReader struct {
	reader io.Reader
	file   *fileProgress
}

func (r *progressReader) Read(p []byte) (n int, err error) {
	n, err = r.reader.Read(p)
	if n > 0 {
		r.file.add(int64(n))
	}
	return
}

// sendResult reports a chunk result without blocking after cancellation.
func sendResult(ctx context.Context, ch chan<- uploadResult, r uploadResult) {
	select {
	case ch <- r:
	case <-ctx.Done():
	}
}

func (c *Client) uploadChunk(ctx context.Context, uploadInfo *uploadInfo) {
	resultChan := uploadInfo.SenderChan

	file, err := os.Open(uploadInfo.LocalFilePath)
	if err != nil {
		sendResult(ctx, resultChan, uploadResult{Index: uploadInfo.Index, UploadId: uploadInfo.UploadId, Error: fmt.Errorf("failed to open file: %w", err)})
		return
	}
	defer file.Close()

	uploadEndpoint := c.uploadEndpoint()
	fileName := filepath.Base(uploadInfo.LocalFilePath)

	// prepare pipe
	pipeReader, pipeWriter := io.Pipe()
	multipartWriter := multipart.NewWriter(pipeWriter)
	hashReader := io.NewSectionReader(file, uploadInfo.FilePiece.Seek, uploadInfo.FilePiece.PieceSize)
	calculatedHashChan := make(chan string, 1)

	fileReader := io.NewSectionReader(file, uploadInfo.FilePiece.Seek, uploadInfo.FilePiece.PieceSize)

	// Bytes are reported as they are read from disk into the request body.
	var proxyReader io.Reader = fileReader
	if uploadInfo.Progress != nil {
		proxyReader = &progressReader{reader: fileReader, file: uploadInfo.Progress}
	}

	// calculate md5 hash
	go func(reader io.Reader, resultChan chan<- string) {
		defer close(resultChan)
		hash := md5.New()
		if _, err := io.Copy(hash, reader); err != nil {
			util.Debugf("error calculating hash: %v", err)
			resultChan <- ""
			return
		}
		resultChan <- hex.EncodeToString(hash.Sum(nil))
	}(hashReader, calculatedHashChan)

	// multipart body writer
	go func() {
		defer pipeWriter.Close()
		defer multipartWriter.Close()

		fileWriter, err := multipartWriter.CreateFormFile("file", "blob")
		if err != nil {
			util.Debugf("error creating part: %v", err)
			return
		}

		_, err = io.Copy(fileWriter, proxyReader)
		if err != nil {
			util.Debugf("error copying part: %v", err)
			return
		}
	}()

	u, err := url.Parse(uploadEndpoint)
	if err != nil {
		sendResult(ctx, resultChan, uploadResult{Index: uploadInfo.Index, UploadId: uploadInfo.UploadId, Error: fmt.Errorf("error parsing url: %w", err)})
		return
	}

	q := u.Query()
	q.Set("method", "upload")
	q.Set("type", "tmpfile")
	q.Set("app_id", appId)
	q.Set("channel", "dubox")
	q.Set("clienttype", "0")
	q.Set("web", "1")
	q.Set("path", fmt.Sprintf("%s/%s", strings.TrimSuffix(uploadInfo.TargetPath, "/"), fileName))
	q.Set("uploadid", uploadInfo.UploadId)
	q.Set("partseq", fmt.Sprintf("%d", uploadInfo.Index))
	u.RawQuery = q.Encode()
	util.Debugf("uploading piece %d to %s", uploadInfo.Index, u.String())

	req, err := http.NewRequest("POST", u.String(), pipeReader)
	if err != nil {
		sendResult(ctx, resultChan, uploadResult{Index: uploadInfo.Index, UploadId: uploadInfo.UploadId, Error: fmt.Errorf("error creating request: %w", err)})
		return
	}

	req = req.WithContext(ctx)

	req.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", c.baseURL)
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}
	req.ContentLength = calcContentLength(uploadInfo.FilePiece.PieceSize, "blob")

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		sendResult(ctx, resultChan, uploadResult{Index: uploadInfo.Index, UploadId: uploadInfo.UploadId, Error: fmt.Errorf("error uploading part: %w", err)})
		return
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		sendResult(ctx, resultChan, uploadResult{Index: uploadInfo.Index, UploadId: uploadInfo.UploadId, Error: fmt.Errorf("error reading response: %w", err)})
		return
	}
	uploadedHash := gjson.GetBytes(body, "md5").String()
	calculatedHash := <-calculatedHashChan
	util.Debugf("upload piece %d response (HTTP %d): %s", uploadInfo.Index, res.StatusCode, truncate(string(body), 2000))

	if uploadedHash == "" {
		sendResult(ctx, resultChan, uploadResult{
			Index:    uploadInfo.Index,
			UploadId: uploadInfo.UploadId,
			Error: fmt.Errorf("upload of piece %d failed (HTTP %d, errno %d, errmsg %q): %s",
				uploadInfo.Index, res.StatusCode,
				gjson.GetBytes(body, "errno").Int(),
				gjson.GetBytes(body, "errmsg").String(),
				truncate(string(body), 300)),
		})
		return
	}

	if uploadedHash != calculatedHash {
		sendResult(ctx, resultChan, uploadResult{
			Index:    uploadInfo.Index,
			UploadId: uploadInfo.UploadId,
			Error: fmt.Errorf("hash mismatch for piece %d: server sent %q, local %q",
				uploadInfo.Index, uploadedHash, calculatedHash),
		})
		return
	}

	sendResult(ctx, resultChan, uploadResult{
		Index:    uploadInfo.Index,
		UploadId: uploadInfo.UploadId,
		MD5:      calculatedHash,
		Error:    nil,
	})
}

func (c *Client) uploadComplete(ctx context.Context, uploadId, destPath string, fileSize int64, blockHashes *[]string) error {
	blockListJSON, err := json.Marshal(*blockHashes)
	if err != nil {
		return fmt.Errorf("error marshaling block list: %v", err)
	}
	blockListJSONstr := string(blockListJSON)

	body, err := util.GetResponse(c.client.R().
		SetContext(ctx).
		SetQueryParams(map[string]string{
			"isdir":    "0",
			"rtype":    "1",
			"bdstoken": c.bdsToken,
			"app_id":   appId,
			"jsToken":  c.jsToken,
		}).
		SetFormData(map[string]string{
			"path":        destPath,
			"size":        fmt.Sprintf("%d", fileSize),
			"uploadid":    uploadId,
			"target_path": c.cwd,
			"block_list":  blockListJSONstr,
		}).
		Post("/api/create"))
	if err != nil {
		return err
	}
	errNo := gjson.GetBytes(body, "errno").Int()
	errMsg := gjson.GetBytes(body, "errmsg").String()

	if errNo != 0 {
		return fmt.Errorf("Error uploading file: %s", errMsg)
	}
	return nil
}

type UploadFile struct {
	LocalPath string
	RemoteDir string
	FileName  string
}

func (c *Client) Upload(uploadFiles []UploadFile, opts *UploadOptions) error {
	return c.UploadContext(context.Background(), uploadFiles, opts)
}

// UploadContext uploads files and cancels in-flight chunk requests when ctx is canceled.
func (c *Client) UploadContext(parent context.Context, uploadFiles []UploadFile, opts *UploadOptions) error {
	if len(uploadFiles) == 0 {
		return fmt.Errorf("No files found to upload.\n")
	}

	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	// Same progress block as downloads: one line per active file plus a
	// summary line.
	progress := newDownloadProgress(os.Stderr, "Uploaded", opts.OnProgress)
	started := time.Now()

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		fileCnt   int
		okCnt     int
		totalSize int64
	)
	pieceChan := make(chan *uploadInfo)

	// Launch goroutines for uploading each chunk
	for range opts.MaxConcurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for info := range pieceChan {
				c.uploadChunk(ctx, info)
			}
		}()
	}

	var uploadDone []chan error

	// finish stops the workers, waits for every collector, clears the
	// progress block and prints the summary. It must be called exactly once
	// on every return path.
	finish := func(cause error) error {
		close(pieceChan)
		wg.Wait()

		var firstErr error
		for _, done := range uploadDone {
			err := <-done
			if err == nil || errors.Is(err, context.Canceled) {
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
		}
		progress.clear()

		mu.Lock()
		if fileCnt > 0 {
			elapsed := time.Since(started).Round(100 * time.Millisecond)
			fmt.Printf("Uploaded %d of %d file(s), %sB in %s\n",
				okCnt, fileCnt, util.ByteCountSI(totalSize), elapsed)
		}
		mu.Unlock()

		if firstErr != nil {
			return fmt.Errorf("upload failed: %w", firstErr)
		}
		return cause
	}

	for _, uploadFile := range uploadFiles {
		if err := ctx.Err(); err != nil {
			return finish(err)
		}
		if opts.ShouldUpload != nil && !opts.ShouldUpload(uploadFile) {
			continue
		}
		destPath := util.GetAbsPath(c.cwd, path.Join(uploadFile.RemoteDir, uploadFile.FileName))
		result, err := c.preCreate(ctx, uploadFile.LocalPath, uploadFile.RemoteDir)
		if err != nil {
			return finish(err)
		}

		pieceCount := len(result.FilePieces)
		fp := progress.startFilePath(filepath.Base(uploadFile.LocalPath), uploadFile.LocalPath, result.FileSize)
		mu.Lock()
		fileCnt++
		mu.Unlock()

		// Launch goroutine to collect upload results
		uploadResultChan := make(chan uploadResult, len(result.FilePieces))
		done := make(chan error, 1)
		uploadDone = append(uploadDone, done)
		wg.Add(1)
		go func(
			uploadId string,
			chunkCount int,
			destPath string,
			fileSize int64,
			uploadResultChan chan uploadResult,
			fp *fileProgress,
			done chan<- error,
		) {
			defer wg.Done()

			var uploadErr error
			defer func() {
				fp.finish(uploadErr == nil)
				if uploadErr == nil {
					mu.Lock()
					okCnt++
					totalSize += fileSize
					mu.Unlock()
				}
				done <- uploadErr
			}()

			blockHashes := make([]string, chunkCount)
			for range blockHashes {
				select {
				case <-ctx.Done():
					uploadErr = ctx.Err()
					return
				case res := <-uploadResultChan:
					if res.Error != nil {
						// Stop the remaining workers so Upload does not
						// hang; the error is reported once the progress
						// block has been cleared.
						uploadErr = res.Error
						cancel()
						return
					}
					blockHashes[res.Index] = res.MD5
				}
			}
			uploadErr = c.uploadComplete(ctx, uploadId, destPath, fileSize, &blockHashes)
		}(result.UploadId, pieceCount, destPath, result.FileSize, uploadResultChan, fp, done)

		// Send chunks to worker goroutines
		for j, piece := range result.FilePieces {
			args := &uploadInfo{
				Index:         j,
				LocalFilePath: uploadFile.LocalPath,
				TargetPath:    uploadFile.RemoteDir,
				FilePiece:     piece,
				UploadId:      result.UploadId,
				SenderChan:    uploadResultChan,
				Progress:      fp,
			}
			select {
			case <-ctx.Done():
				// Let the workers and collectors finish so no goroutine
				// outlives Upload.
				return finish(ctx.Err())
			case pieceChan <- args:
			}
		}

		if opts.SequentialFiles {
			uploadErr := <-done
			uploadDone = uploadDone[:len(uploadDone)-1]
			if uploadErr != nil {
				return finish(uploadErr)
			}
		}
	}

	return finish(nil)
}
