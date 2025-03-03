package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			fmt.Fprint(w, `{"title":"x"}`)
		case "/invalid":
			fmt.Fprint(w, `<html>`)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{}`)
		}
	}))
	defer srv.Close()

	if m, err := findMedia(srv.URL + "/ok"); err != nil || m.Title != "x" {
		t.Errorf("got %q (%v)", m.Title, err)
	}
	for _, path := range []string{"/invalid", "/missing"} {
		if _, err := findMedia(srv.URL + path); err == nil {
			t.Errorf("%s: expected an error", path)
		}
	}
}

// A broken event must not prevent the following ones from being downloaded.
func TestSyncContinuesAfterErrors(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/public/conferences":
			fmt.Fprintf(w, `{"conferences":[{"acronym":"c","title":"conf","url":"%s/c"}]}`, srv.URL)
		case "/c":
			fmt.Fprintf(w, `{"events":[{"title":"broken","url":"%[1]s/404"},{"title":"empty","url":"%[1]s/empty"},{"title":"good","url":"%[1]s/good"}]}`, srv.URL)
		case "/empty":
			fmt.Fprint(w, `{"recordings":[]}`)
		case "/good":
			fmt.Fprintf(w, `{"recordings":[{"mime_type":"video/mp4","width":1920,"recording_url":"%s/file"}]}`, srv.URL)
		case "/file":
			fmt.Fprint(w, content)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// source is a host name prefixed with "api.", so redirect it to the test server
	oldAPI, oldDownload, oldPath, oldSource := apiClient, downloadClient, downloadPath, source
	defer func() {
		apiClient, downloadClient, downloadPath, source = oldAPI, oldDownload, oldPath, oldSource
	}()
	client := srv.Client()
	base := client.Transport
	client.Transport = roundTripper(func(r *http.Request) (*http.Response, error) {
		r = r.Clone(r.Context())
		r.URL.Host = strings.TrimPrefix(srv.URL, "https://")
		return base.RoundTrip(r)
	})
	apiClient, downloadClient = client, client
	downloadPath, source = t.TempDir(), "example.invalid"

	err := syncConferences()
	if err == nil || !strings.HasPrefix(err.Error(), "1 ") {
		t.Errorf("expected exactly one failure, got %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(downloadPath, "conf", "good.mp4")); err != nil || string(got) != content {
		t.Errorf("got content %q (%v)", got, err)
	}
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
