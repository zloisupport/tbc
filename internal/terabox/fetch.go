package terabox

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// FetchFile downloads a whole file into memory, for viewing it in the
// program. Files larger than maxSize are refused before the transfer.
// fileId may be 0, in which case the parent folder is listed to find it.
func (c *Client) FetchFile(ctx context.Context, remotePath string, fileId uint64, maxSize int64) ([]byte, error) {
	link, err := c.fetchDownloadLink(ctx, remotePath, fileId)
	if err != nil {
		return nil, err
	}
	if maxSize > 0 && int64(link.FileSize) > maxSize {
		return nil, fmt.Errorf("file is too large (%d bytes, limit %d)", link.FileSize, maxSize)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link.Dlink, nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", c.baseURL)
	for _, cookie := range c.cookies {
		req.AddCookie(cookie)
	}
	resp, err := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("sending request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code %d", resp.StatusCode)
	}

	limit := maxSize
	if limit <= 0 {
		limit = int64(link.FileSize)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("reading response: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file is larger than %d bytes", limit)
	}
	if link.FileSize > 0 && len(data) != link.FileSize {
		return nil, fmt.Errorf("received %d of %d bytes", len(data), link.FileSize)
	}
	return data, nil
}
