package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/kennygrant/sanitize"
	"github.com/muesli/goprogressbar"
)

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
		lang = " [" + m.Language + "]"
	}

	path := filepath.Join(downloadPath, sanitize.Path(v.Title))
	basename := fmt.Sprintf("%s%s%s%s", author, sanitize.BaseName(e.Title), subtitle, lang) + "." + extensionForMimeTypes[m.MimeType]
	filename := filepath.Join(path, basename)
	partialFilename := filename + ".part"

	if _, err := os.Stat(filename); err == nil {
		fmt.Println("File", filename, "already exists - skipping!")
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	if err := os.MkdirAll(path, 0755); err != nil {
		return err
	}

	var resumeAtOffset int64
	if partialFile, err := os.Stat(partialFilename); err == nil {
		resumeAtOffset = partialFile.Size()
	} else if !os.IsNotExist(err) {
		return err
	}

	req, err := http.NewRequest("GET", m.RecordingURL, nil)
	if err != nil {
		return err
	}
	if resumeAtOffset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeAtOffset))
		fmt.Println("Resuming:", m.RecordingURL)
	} else {
		fmt.Println("Downloading:", m.RecordingURL)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		if resumeAtOffset > 0 {
			fmt.Println("Server does not support resume, restarting download")
			resumeAtOffset = 0
		}
	case http.StatusPartialContent:
		if cr := resp.Header.Get("Content-Range"); cr != "" {
			var start int64
			if _, err := fmt.Sscanf(cr, "bytes %d-", &start); err != nil || start != resumeAtOffset {
				return fmt.Errorf("unexpected Content-Range %q for offset %d", cr, resumeAtOffset)
			}
		}
	case http.StatusRequestedRangeNotSatisfiable:
		if err := os.Rename(partialFilename, filename); err != nil {
			return err
		}
		fmt.Println("File", filename, "is already fully downloaded")
		return nil
	default:
		return fmt.Errorf("bad status: %s", resp.Status)
	}

	flag := os.O_CREATE | os.O_WRONLY
	if resumeAtOffset == 0 {
		flag |= os.O_TRUNC
	}
	out, err := os.OpenFile(partialFilename, flag, 0644)
	if err != nil {
		return err
	}
	defer out.Close()

	if resumeAtOffset > 0 {
		if _, err := out.Seek(resumeAtOffset, io.SeekStart); err != nil {
			return err
		}
	}

	total := int64(-1)
	if resp.ContentLength >= 0 {
		total = resp.ContentLength + resumeAtOffset
	}
	pb := &goprogressbar.ProgressBar{
		Text:    basename,
		Total:   total,
		Current: resumeAtOffset,
		Width:   60,
		PrependTextFunc: func(p *goprogressbar.ProgressBar) string {
			return fmt.Sprintf("%s / %s",
				SizeToString(uint64(p.Current)),
				SizeToString(uint64(p.Total)))
		},
	}

	src := io.TeeReader(resp.Body, &WriteProgressBar{ProgressBar: pb})
	if _, err := io.Copy(out, src); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := os.Rename(partialFilename, filename); err != nil {
		return err
	}

	fmt.Println()
	return nil
}
