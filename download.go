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

	var resumeAtOffset int64 = 0
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		if err := os.MkdirAll(path, 0755); err != nil {
			return err
		}

		// Check for partially downloaded file
		if partialFile, err := os.Stat(partialFilename); err == nil {
			resumeAtOffset = partialFile.Size()
		}

		// Create or append to partial file
		flag := os.O_CREATE | os.O_WRONLY
		if resumeAtOffset > 0 {
			flag |= os.O_APPEND
			fmt.Println("Resuming:", m.RecordingURL)
		} else {
			fmt.Println("Downloading:", m.RecordingURL)
		}

		out, err := os.OpenFile(partialFilename, flag, 0644)
		if err != nil {
			return err
		}
		defer out.Close()

		// Create request with Range header if resuming
		req, err := http.NewRequest("GET", m.RecordingURL, nil);
		if err != nil {
			return err
		}
		if resumeAtOffset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", resumeAtOffset))
		}

		client := &http.Client{}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()

		// server supports resume?
		if resumeAtOffset > 0 && resp.StatusCode != http.StatusPartialContent {
			fmt.Println("Server does not support resume, restarting download")
			resumeAtOffset = 0
			out.Close()
			os.Remove(partialFilename)

			// restart download by opening file truncated
			out, err = os.OpenFile(partialFilename, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
			if err != nil {
				return err
			}
			defer out.Close()
		} else if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			return fmt.Errorf("bad status: %s", resp.Status)
		}

		pb := &goprogressbar.ProgressBar{
			Text:    filename,
			Total:   resp.ContentLength + resumeAtOffset,
			Current: resumeAtOffset,
			Width:   60,
			PrependTextFunc: func(p *goprogressbar.ProgressBar) string {
				return fmt.Sprintf("%s / %s",
					SizeToString(uint64(p.Current)),
					SizeToString(uint64(p.Total)))
			},
		}

		src := io.TeeReader(resp.Body, &WriteProgressBar{ProgressBar: pb})
		_, err = io.Copy(out, src)
		if err != nil {
			return err
		}

		// Rename partial file to final filename
		err = os.Rename(partialFilename, filename)
		if err != nil {
			return err
		}

		fmt.Println()
	} else {
		fmt.Println("File", filename, "already exists - skipping!")
	}

	return nil
}
