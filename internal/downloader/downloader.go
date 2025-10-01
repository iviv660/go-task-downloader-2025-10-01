package downloader

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var ErrAlreadyComplete = errors.New("file already complete")

type OnProgress func(n int64)
type OnMeta func(fileName string, totalSize int64)

type Config struct {
	HTTPTimeout time.Duration
	BufferSize  int
	AllowResume bool
}

type Client struct {
	http *http.Client
	cfg  Config
}

func New(cfg Config) *Client {
	if cfg.BufferSize <= 0 {
		cfg.BufferSize = 256 * 1024
	}
	return &Client{
		http: &http.Client{Timeout: cfg.HTTPTimeout},
		cfg:  cfg,
	}
}

func (c *Client) Download(ctx context.Context, rawURL, tmpPath, finalPath string, onMeta OnMeta, onProgress OnProgress) error {
	if _, err := os.Stat(finalPath); err == nil {
		if _, err2 := os.Stat(tmpPath); err2 != nil {
			return ErrAlreadyComplete
		}
	}

	total, acceptRanges := c.head(ctx, rawURL)
	if onMeta != nil {
		onMeta("", total)
	}

	var startAt int64
	if fi, err := os.Stat(tmpPath); err == nil {
		startAt = fi.Size()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	if c.cfg.AllowResume && startAt > 0 && acceptRanges {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", startAt))
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		if err := os.Rename(tmpPath, finalPath); err != nil {
			return err
		}
		return nil
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("http %d", resp.StatusCode)
	}

	if onMeta != nil {
		if cd := resp.Header.Get("Content-Disposition"); cd != "" {
			if name := parseFileNameFromCD(cd); name != "" {
				onMeta(name, total)
			}
		}
	}

	var f *os.File
	if startAt == 0 {
		if err := os.MkdirAll(filepath.Dir(tmpPath), 0o755); err != nil {
			return err
		}
		f, err = os.Create(tmpPath)
	} else {
		f, err = os.OpenFile(tmpPath, os.O_WRONLY|os.O_APPEND, 0o644)
	}
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, c.cfg.BufferSize)
	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				return wErr
			}
			if onProgress != nil {
				onProgress(int64(n))
			}
		}
		if rErr != nil {
			if rErr == io.EOF {
				break
			}
			return rErr
		}
	}

	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return err
	}
	return nil
}

func (c *Client) head(ctx context.Context, rawURL string) (int64, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return -1, false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return -1, false
	}
	defer resp.Body.Close()

	size := int64(-1)
	if cl := resp.Header.Get("Content-Length"); cl != "" {
		if n, err := strconv.ParseInt(cl, 10, 64); err == nil && n >= 0 {
			size = n
		}
	}
	accept := strings.EqualFold(resp.Header.Get("Accept-Ranges"), "bytes")
	return size, accept
}

func GuessName(raw string) string {
	u, err := url.Parse(raw)
	if err == nil {
		base := filepath.Base(u.Path)
		if base != "" && base != "/" && base != "." {
			return base
		}
	}
	h := sha1.Sum([]byte(raw))
	return fmt.Sprintf("%x", h[:6])
}

func parseFileNameFromCD(cd string) string {
	if cd == "" {
		return ""
	}
	cd = strings.TrimSpace(cd)
	parts := strings.Split(cd, ";")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if strings.HasPrefix(strings.ToLower(p), "filename=") {
			val := strings.TrimPrefix(p, "filename=")
			val = strings.Trim(val, `"`)
			return filepath.Base(val)
		}
	}
	return ""
}
