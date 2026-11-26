package deps

import (
	"archive/zip"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const tailSize = 1 << 20

const stallTimeout = 60 * time.Second

type progressFunc func(done, total int64)

var contentRangeRe = regexp.MustCompile(`^bytes (\d+)-(\d+)/(\d+)$`)

func (m *Manager) get(ctx context.Context, url string, header http.Header, want ...int) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	for _, code := range want {
		if resp.StatusCode == code {
			return resp, nil
		}
	}
	resp.Body.Close()
	return nil, fmt.Errorf("сервер ответил %s (%s)", resp.Status, shortURL(url))
}

func (m *Manager) fetchFile(ctx context.Context, url, dst string, progress progressFunc) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	resp, err := m.get(ctx, url, nil, http.StatusOK)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	h := sha256.New()
	body := newWatchedReader(resp.Body, cancel, resp.ContentLength, progress)
	if err := writeAtomically(dst, io.TeeReader(body, h), nil); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (m *Manager) fetchZipEntry(ctx context.Context, url, entry, dst string, progress progressFunc) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	resp, err := m.get(ctx, url, http.Header{"Range": {"bytes=0-0"}}, http.StatusOK, http.StatusPartialContent)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusOK {
		defer resp.Body.Close()
		return m.extractFromFullDownload(resp, cancel, entry, dst, progress)
	}
	resp.Body.Close()
	match := contentRangeRe.FindStringSubmatch(resp.Header.Get("Content-Range"))
	if match == nil {
		return fmt.Errorf("непонятный ответ сервера: Content-Range %q", resp.Header.Get("Content-Range"))
	}
	size, _ := strconv.ParseInt(match[3], 10, 64)
	remote := &remoteFile{m: m, ctx: ctx, url: resp.Request.URL.String()}
	tailOff := max(size-tailSize, 0)
	tail := make([]byte, size-tailOff)
	if _, err := remote.ReadAt(tail, tailOff); err != nil {
		return err
	}
	remote.tail, remote.tailOff = tail, tailOff

	zr, err := zip.NewReader(remote, size)
	if err != nil {
		return fmt.Errorf("не удалось прочитать архив: %w", err)
	}
	f, err := findEntry(zr, entry)
	if err != nil {
		return err
	}
	off, err := f.DataOffset()
	if err != nil {
		return err
	}
	end := off + int64(f.CompressedSize64) - 1
	data, err := m.get(ctx, remote.url, http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", off, end)}}, http.StatusPartialContent)
	if err != nil {
		return err
	}
	defer data.Body.Close()
	body := newWatchedReader(data.Body, cancel, int64(f.CompressedSize64), progress)
	return extractEntry(f, body, dst)
}

func (m *Manager) extractFromFullDownload(resp *http.Response, cancel func(), entry, dst string, progress progressFunc) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), "archive-*.zip")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	body := newWatchedReader(resp.Body, cancel, resp.ContentLength, progress)
	size, err := io.Copy(tmp, body)
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(tmp, size)
	if err != nil {
		return fmt.Errorf("не удалось прочитать архив: %w", err)
	}
	f, err := findEntry(zr, entry)
	if err != nil {
		return err
	}
	off, err := f.DataOffset()
	if err != nil {
		return err
	}
	return extractEntry(f, io.NewSectionReader(tmp, off, int64(f.CompressedSize64)), dst)
}

func findEntry(zr *zip.Reader, entry string) (*zip.File, error) {
	for _, f := range zr.File {
		if f.Name == entry || strings.HasSuffix(f.Name, "/"+entry) {
			return f, nil
		}
	}
	return nil, fmt.Errorf("в архиве нет файла %s", entry)
}

func extractEntry(f *zip.File, compressed io.Reader, dst string) error {
	var data io.Reader
	switch f.Method {
	case zip.Store:
		data = compressed
	case zip.Deflate:
		fr := flate.NewReader(compressed)
		defer fr.Close()
		data = fr
	default:
		return fmt.Errorf("неподдерживаемое сжатие в архиве (%d)", f.Method)
	}
	crc := crc32.NewIEEE()
	return writeAtomically(dst, io.TeeReader(data, crc), func() error {
		if crc.Sum32() != f.CRC32 {
			return errors.New("архив скачался с ошибками — попробуйте ещё раз")
		}
		return nil
	})
}

func writeAtomically(dst string, r io.Reader, check func() error) error {
	tmp := dst + ".download"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && check != nil {
		err = check()
	}
	if err == nil {
		err = replaceFile(tmp, dst)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

func replaceFile(src, dst string) error {
	var err error
	for i := 0; i < 10; i++ {
		if err = os.Rename(src, dst); err == nil {
			return nil
		}
		time.Sleep(time.Duration(i+1) * 300 * time.Millisecond)
	}
	return err
}

type remoteFile struct {
	m       *Manager
	ctx     context.Context
	url     string
	tail    []byte
	tailOff int64
}

func (r *remoteFile) ReadAt(p []byte, off int64) (int, error) {
	if off >= r.tailOff && off+int64(len(p)) <= r.tailOff+int64(len(r.tail)) {
		return copy(p, r.tail[off-r.tailOff:]), nil
	}
	resp, err := r.m.get(r.ctx, r.url, http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", off, off+int64(len(p))-1)}},
		http.StatusPartialContent)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return io.ReadFull(resp.Body, p)
}

type watchedReader struct {
	r        io.Reader
	total    int64
	done     int64
	progress progressFunc
	timer    *time.Timer
}

func newWatchedReader(r io.Reader, cancel func(), total int64, progress progressFunc) *watchedReader {
	return &watchedReader{r: r, total: total, progress: progress, timer: time.AfterFunc(stallTimeout, cancel)}
}

func (w *watchedReader) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if n > 0 {
		w.timer.Reset(stallTimeout)
		w.done += int64(n)
		if w.progress != nil {
			w.progress(w.done, w.total)
		}
	}
	if err != nil {
		w.timer.Stop()
	}
	return n, err
}

func shortURL(url string) string {
	if i := strings.Index(url, "?"); i > 0 {
		return url[:i]
	}
	return url
}
