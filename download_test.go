package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/muesli/goprogressbar"
)

const content = "0123456789"

var modTime = time.Date(2024, 12, 27, 12, 0, 0, 0, time.UTC)

func TestFetch(t *testing.T) {
	lastModified := modTime.Format(http.TimeFormat)

	tests := []struct {
		name     string
		partial  string
		info     *partialInfo // URL is a path, the server's address gets prepended
		noRanges bool
		requests []string // expected Range headers
	}{
		{name: "fresh download", requests: []string{""}},
		{name: "resume", partial: "0123", info: &partialInfo{"/f", 10, lastModified},
			requests: []string{"bytes=4-"}},
		{name: "already complete", partial: content, info: &partialInfo{"/f", 10, lastModified}},
		{name: "partial file without info", partial: "XXXX", requests: []string{""}},
		{name: "partial file of another recording", partial: "XXXX", info: &partialInfo{"/sd", 10, lastModified},
			requests: []string{""}},
		{name: "partial file too large", partial: "XXXXXXXXXXXXXX", info: &partialInfo{"/f", 10, lastModified},
			requests: []string{""}},
		{name: "remote size changed", partial: "XXXX", info: &partialInfo{"/f", 20, lastModified},
			requests: []string{"bytes=4-", ""}},
		{name: "remote file modified", partial: "XXXX", info: &partialInfo{"/f", 10, "earlier"},
			requests: []string{"bytes=4-", ""}},
		{name: "range not satisfiable", partial: "XXXXXXXXXXXXXX", info: &partialInfo{"/f", 20, lastModified},
			requests: []string{"bytes=14-", ""}},
		{name: "server without range support", partial: "XXXX", info: &partialInfo{"/f", 10, lastModified}, noRanges: true,
			requests: []string{"bytes=4-"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var requests []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests = append(requests, r.Header.Get("Range"))
				if test.noRanges {
					r.Header.Del("Range")
				}
				http.ServeContent(w, r, "", modTime, strings.NewReader(content))
			}))
			defer srv.Close()

			filename := filepath.Join(t.TempDir(), "f.mp4")
			if test.partial != "" {
				if err := os.WriteFile(filename+".part", []byte(test.partial), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if test.info != nil {
				info := *test.info
				info.URL = srv.URL + info.URL
				if err := writePartialInfo(filename+".part.json", info); err != nil {
					t.Fatal(err)
				}
			}

			if err := fetch(srv.URL+"/f", filename); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filename); err != nil || string(got) != content {
				t.Errorf("got content %q (%v)", got, err)
			}
			if strings.Join(requests, ",") != strings.Join(test.requests, ",") || len(requests) != len(test.requests) {
				t.Errorf("got requests %q; want %q", requests, test.requests)
			}
			if left, _ := filepath.Glob(filename + ".part*"); len(left) > 0 {
				t.Errorf("leftover files: %v", left)
			}
		})
	}
}

// An interrupted download must fail, but be resumable afterwards.
func TestFetchInterrupted(t *testing.T) {
	interrupt := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if interrupt {
			w.Header().Set("Content-Length", "10")
			w.Header().Set("Last-Modified", modTime.Format(http.TimeFormat))
			_, _ = w.Write([]byte(content[:4]))
			return
		}
		if got := r.Header.Get("Range"); got != "bytes=4-" {
			t.Errorf("got Range %q", got)
		}
		http.ServeContent(w, r, "", modTime, strings.NewReader(content))
	}))
	defer srv.Close()

	filename := filepath.Join(t.TempDir(), "f.mp4")
	if err := fetch(srv.URL, filename); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := os.Stat(filename); !os.IsNotExist(err) {
		t.Fatal("interrupted download must not get its final name")
	}

	interrupt = false
	if err := fetch(srv.URL, filename); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filename); string(got) != content {
		t.Errorf("got content %q", got)
	}
}

func TestProgressTextUnknownTotal(t *testing.T) {
	if got := progressText(&goprogressbar.ProgressBar{Current: 5, Total: -1}); got != "5B" {
		t.Errorf("got %q", got)
	}
}

func TestDownloadSanitizesLanguage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(content))
	}))
	defer srv.Close()

	oldPath := downloadPath
	defer func() { downloadPath = oldPath }()
	downloadPath = t.TempDir()

	err := download(Conference{Title: "conf"}, Event{Title: "talk", OriginalLanguage: "deu"},
		Recording{Language: "/../../eng", MimeType: "video/mp4", RecordingURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(downloadPath, "conf", "*.mp4"))
	if len(files) != 1 {
		t.Errorf("download left its directory: %v", files)
	}
}
