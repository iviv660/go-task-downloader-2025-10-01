package worker

import (
	"context"
	"crypto/sha1"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/internal/domain"
	"app/internal/queue"
	"app/internal/usecase"
)

type Pool struct {
	svc      *usecase.Service
	q        *queue.InMemory
	dataRoot string
	n        int

	wg     sync.WaitGroup
	client *http.Client
}

type Config struct {
	Workers     int
	HTTPTimeout time.Duration
}

func NewPool(svc *usecase.Service, q *queue.InMemory, dataRoot string, cfg Config) *Pool {
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	return &Pool{
		svc:      svc,
		q:        q,
		dataRoot: filepath.Clean(dataRoot),
		n:        cfg.Workers,
		client:   &http.Client{Timeout: cfg.HTTPTimeout},
	}
}

func (p *Pool) Start(ctx context.Context) {
	for i := 0; i < p.n; i++ {
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case wi, ok := <-p.q.Next():
					if !ok {
						return
					}
					p.process(ctx, wi.TaskID, wi.ItemIndex)
				}
			}
		}()
	}
}

func (p *Pool) Wait() { p.wg.Wait() }

func (p *Pool) process(ctx context.Context, taskID string, idx int) {
	if err := p.svc.StartItem(ctx, taskID, idx); err != nil {
		return
	}

	task, err := p.svc.GetTask(ctx, taskID)
	if err != nil || idx < 0 || idx >= len(task.Items) {
		return
	}
	it := task.Items[idx]

	taskDir := filepath.Join(p.dataRoot, taskID)
	_ = os.MkdirAll(taskDir, 0o755)

	name := it.FileName
	if name == "" {
		name = guessName(it.URL)
		_ = p.svc.SetItemFileName(ctx, taskID, idx, name)
	}
	tmpPath := filepath.Join(taskDir, name+".part")
	dstPath := filepath.Join(taskDir, name)

	var startAt int64
	if fi, err := os.Stat(tmpPath); err == nil {
		startAt = fi.Size()
	}

	total, acceptRanges := p.head(ctx, it.URL)
	if total >= 0 && it.Size < 0 {
		_ = p.svc.SetItemSize(ctx, taskID, idx, total)
	}

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, it.URL, nil)
	if startAt > 0 && acceptRanges {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", startAt))
	}

	resp, err := p.client.Do(req)
	if err != nil {
		p.fail(ctx, taskID, idx, err.Error(), true)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		if err := os.Rename(tmpPath, dstPath); err != nil {
			p.fail(ctx, taskID, idx, err.Error(), true)
			return
		}
		_ = p.svc.CompleteItem(ctx, taskID, idx)
		return
	}

	if resp.StatusCode >= 400 {
		p.fail(ctx, taskID, idx, fmt.Sprintf("http %d", resp.StatusCode), true)
		return
	}

	if cd := resp.Header.Get("Content-Disposition"); it.FileName == "" {
		if parsed := parseFileNameFromCD(cd); parsed != "" {
			name = parsed
			dstPath = filepath.Join(taskDir, name)
			tmpPath = dstPath + ".part"
			_ = p.svc.SetItemFileName(ctx, taskID, idx, name)
		}
	}

	var f *os.File
	if startAt == 0 {
		f, err = os.Create(tmpPath)
	} else {
		f, err = os.OpenFile(tmpPath, os.O_WRONLY|os.O_APPEND, 0o644)
	}
	if err != nil {
		p.fail(ctx, taskID, idx, err.Error(), true)
		return
	}
	defer f.Close()

	buf := make([]byte, 256*1024)
	copyDone := make(chan error, 1)
	go func() {
		for {
			n, rErr := resp.Body.Read(buf)
			if n > 0 {
				if _, wErr := f.Write(buf[:n]); wErr != nil {
					copyDone <- wErr
					return
				}
				_ = p.svc.ReportProgress(ctx, taskID, idx, int64(n))
			}
			if rErr != nil {
				if rErr == io.EOF {
					copyDone <- nil
				} else {
					copyDone <- rErr
				}
				return
			}
		}
	}()

	select {
	case err = <-copyDone:
	case <-ctx.Done():
		err = ctx.Err()
	}

	if err != nil {
		p.fail(ctx, taskID, idx, err.Error(), true)
		return
	}

	if err := f.Sync(); err != nil {
		p.fail(ctx, taskID, idx, err.Error(), true)
		return
	}
	if err := f.Close(); err != nil {
		p.fail(ctx, taskID, idx, err.Error(), true)
		return
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		p.fail(ctx, taskID, idx, err.Error(), true)
		return
	}

	_ = p.svc.CompleteItem(ctx, taskID, idx)
}

func (p *Pool) fail(ctx context.Context, taskID string, idx int, msg string, canRetry bool) {
	_, _ = p.svc.FailItem(ctx, taskID, idx, msg, canRetry, 3)
}

func (p *Pool) head(ctx context.Context, rawURL string) (size int64, acceptRanges bool) {
	size = domain.UnknownSize
	acceptRanges = false

	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	if cl := resp.Header.Get("Content-Length"); cl != "" {
		if n, err := strconv.ParseInt(cl, 10, 64); err == nil && n >= 0 {
			size = n
		}
	}
	acceptRanges = strings.EqualFold(resp.Header.Get("Accept-Ranges"), "bytes")
	return
}

func guessName(raw string) string {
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
			val = filepath.Base(val)
			return val
		}
	}
	return ""
}
