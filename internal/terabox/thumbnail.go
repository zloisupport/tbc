package terabox

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"tbc/internal/util"
)

// maxThumbnailBytes bounds a preview download so a wrong URL cannot pull a
// whole file into memory.
const maxThumbnailBytes = 4 << 20

// FetchThumbnail downloads a preview image returned in Item.Thumbs. The
// request carries the session cookies, which the thumbnail host requires.
func (c *Client) FetchThumbnail(ctx context.Context, thumbURL string) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(thumbURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil, fmt.Errorf("thumbnail: invalid URL %q", thumbURL)
	}
	body, err := util.GetResponse(c.client.R().
		SetContext(ctx).
		SetCookies(c.cookies).
		Get(u.String()))
	if err != nil {
		return nil, fmt.Errorf("thumbnail: %w", err)
	}
	if len(body) == 0 {
		return nil, fmt.Errorf("thumbnail: empty response")
	}
	if len(body) > maxThumbnailBytes {
		return nil, fmt.Errorf("thumbnail: response too large (%d bytes)", len(body))
	}
	return body, nil
}
