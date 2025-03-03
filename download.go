package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kennygrant/sanitize"
	"github.com/muesli/goprogressbar"
)

// downloadClient has no overall timeout, as media downloads may take hours. Only
// connecting and waiting for the response headers is limited.
var downloadClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		IdleConnTimeout:       90 * time.Second,
	},
}

// WriteProgressBar is an io.Writer that updates a download progress-bar
type WriteProgressBar struct {
	ProgressBar *goprogressbar.ProgressBar
}

// SizeToString returns a human-readable string for file-sizes
func SizeToString(size uint64) (str string) {
	b := float64(size)

	switch {
	case size >= 1<<60:
		str = fmt.Sprintf("%.2f EiB", b/(1<<60))
	case size >= 1<<50:
		str = fmt.Sprintf("%.2f PiB", b/(1<<50))
	case size >= 1<<40:
		str = fmt.Sprintf("%.2f TiB", b/(1<<40))
	case size >= 1<<30:
		str = fmt.Sprintf("%.2f GiB", b/(1<<30))
	case size >= 1<<20:
		str = fmt.Sprintf("%.2f MiB", b/(1<<20))
	case size >= 1<<10:
		str = fmt.Sprintf("%.2f KiB", b/(1<<10))
	default:
		str = fmt.Sprintf("%dB", size)
	}

	return
}

// Write updates the progress-bar
func (wc *WriteProgressBar) Write(p []byte) (int, error) {
	n := len(p)
	wc.ProgressBar.Current += int64(n)
	wc.ProgressBar.LazyPrint()

	return n, nil
}

func download(v Conference, e Event, m Recording) error {
	author := ""
	subtitle := ""
	lang := ""
	if len(e.Persons) > 0 {
		author = sanitize.BaseName(e.Persons[0]) + " - "
	}
	if len(e.Subtitle) > 0 {
		subtitle = " (" + sanitize.BaseName(e.Subtitle) + ")"
	}
	if e.OriginalLanguage != m.Language {
		lang = " [" + sanitize.BaseName(m.Language) + "]"
	}

	path := filepath.Join(downloadPath, sanitize.Path(v.Title))
	basename := fmt.Sprintf("%s%s%s%s", author, sanitize.BaseName(e.Title), subtitle, lang) + "." + extensionForMimeTypes[strings.ToLower(m.MimeType)]
	filename := filepath.Join(path, basename)

	if _, err := os.Stat(filename); err == nil {
		fmt.Println("File", filename, "already exists - skipping!")
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	if err := os.MkdirAll(path, 0755); err != nil {
		return err
	}

	if err := fetch(m.RecordingURL, filename); err != nil {
		return err
	}

	fmt.Println()
	return nil
}

// partialInfo describes the remote file a partial download belongs to. It is
// stored next to the partial file, so that a download is only resumed with data
// of the very same file.
//
// ETags are deliberately not used: the CDN redirects to varying mirrors, which
// report different ETags for identical files.
type partialInfo struct {
	URL          string `json:"url"`
	Size         int64  `json:"size"` // -1 if unknown
	LastModified string `json:"last_modified"`
}

func readPartialInfo(filename string) (partialInfo, error) {
	var info partialInfo
	f, err := os.Open(filename)
	if err != nil {
		return info, err
	}
	defer f.Close()

	err = json.NewDecoder(f).Decode(&info)
	return info, err
}

func writePartialInfo(filename string, info partialInfo) error {
	f, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	if err := json.NewEncoder(f).Encode(info); err != nil {
		return err
	}
	return f.Close()
}

// resumeOffset returns the offset at which the download of url can be resumed,
// or 0 if it has to start from the beginning.
func resumeOffset(url, partialFilename, infoFilename string) (int64, partialInfo, error) {
	stat, err := os.Stat(partialFilename)
	if os.IsNotExist(err) {
		return 0, partialInfo{}, nil
	} else if err != nil {
		return 0, partialInfo{}, err
	}

	info, err := readPartialInfo(infoFilename)
	if err != nil || info.URL != url || (info.Size >= 0 && stat.Size() > info.Size) {
		// we can't tell what the partial file contains, or it's something else
		return 0, partialInfo{}, nil
	}
	return stat.Size(), info, nil
}

// canResume reports whether resp continues the file described by info at offset.
func canResume(resp *http.Response, info partialInfo, offset int64) bool {
	var start, end, size int64
	cr := resp.Header.Get("Content-Range")
	if _, err := fmt.Sscanf(cr, "bytes %d-%d/%d", &start, &end, &size); err != nil {
		return false
	}
	return start == offset && size == info.Size &&
		resp.Header.Get("Last-Modified") == info.LastModified
}

func get(url string, offset int64) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	return downloadClient.Do(req)
}

// fetch downloads url to filename, resuming an earlier partial download if possible.
func fetch(url, filename string) error {
	partialFilename := filename + ".part"
	infoFilename := partialFilename + ".json"

	offset, info, err := resumeOffset(url, partialFilename, infoFilename)
	if err != nil {
		return err
	}
	if offset > 0 && offset == info.Size {
		fmt.Println("File", filename, "is already fully downloaded")
		return finish(partialFilename, infoFilename, filename)
	}

	if offset > 0 {
		fmt.Println("Resuming:", url)
	} else {
		fmt.Println("Downloading:", url)
	}
	resp, err := get(url, offset)
	if err != nil {
		return err
	}
	defer func() { resp.Body.Close() }()

	if offset > 0 && (resp.StatusCode == http.StatusRequestedRangeNotSatisfiable ||
		(resp.StatusCode == http.StatusPartialContent && !canResume(resp, info, offset))) {
		fmt.Println("Partial download doesn't match the remote file, restarting download")
		resp.Body.Close()
		offset = 0
		again, err := get(url, 0)
		if err != nil {
			return err
		}
		resp = again
	}

	flag := os.O_CREATE | os.O_WRONLY
	switch {
	case resp.StatusCode == http.StatusOK:
		if offset > 0 {
			fmt.Println("Server does not support resume, restarting download")
			offset = 0
		}
		flag |= os.O_TRUNC
	case resp.StatusCode == http.StatusPartialContent && offset > 0:
		flag |= os.O_APPEND
	default:
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	out, err := os.OpenFile(partialFilename, flag, 0644)
	if err != nil {
		return err
	}
	defer out.Close()

	total := info.Size
	if offset == 0 {
		total = resp.ContentLength
		// written after truncating the partial file, so it never describes older data
		err := writePartialInfo(infoFilename, partialInfo{
			URL:          url,
			Size:         total,
			LastModified: resp.Header.Get("Last-Modified"),
		})
		if err != nil {
			return err
		}
	}

	pb := &goprogressbar.ProgressBar{
		Text:            filepath.Base(filename),
		Total:           total,
		Current:         offset,
		Width:           60,
		PrependTextFunc: progressText,
	}
	src := io.TeeReader(resp.Body, &WriteProgressBar{ProgressBar: pb})
	if _, err := io.Copy(out, src); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return finish(partialFilename, infoFilename, filename)
}

// finish moves a completed partial download to its final name.
func finish(partialFilename, infoFilename, filename string) error {
	if err := os.Rename(partialFilename, filename); err != nil {
		return err
	}
	if err := os.Remove(infoFilename); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func progressText(p *goprogressbar.ProgressBar) string {
	if p.Total < 0 {
		return SizeToString(uint64(p.Current))
	}
	return fmt.Sprintf("%s / %s", SizeToString(uint64(p.Current)), SizeToString(uint64(p.Total)))
}
