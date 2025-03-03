package main

import "testing"

func TestSelectRecording(t *testing.T) {
	rec := func(url, lang, mime string, width int64) Recording {
		return Recording{RecordingURL: url, Language: lang, MimeType: mime, Width: width, HighQuality: width >= 1280}
	}
	mp4 := rec("deu-mp4", "deu", "video/mp4", 1920)
	webm := rec("deu-webm", "deu", "video/webm", 1920)
	sdWebm := rec("deu-sd-webm", "deu", "video/webm", 720)
	mp3 := rec("deu-mp3", "deu", "audio/mpeg", 0)
	engMp4 := rec("eng-mp4", "eng", "video/mp4", 1920)
	engMp3 := rec("eng-mp3", "eng", "audio/mpeg", 0)
	engVtt := rec("eng-vtt", "eng", "text/vtt", 0)
	multi := rec("multi-webm", "deu-eng", "video/webm", 1920)

	tests := []struct {
		name       string
		recordings []Recording
		language   string
		mime       string
		hd         bool
		want       string // empty if nothing should be selected
	}{
		{"MIME order at equal resolution", []Recording{mp4, webm}, "", "", false, "deu-webm"},
		{"resolution beats MIME order", []Recording{mp4, sdWebm}, "", "", false, "deu-mp4"},
		{"requested MIME beats resolution", []Recording{mp4, sdWebm}, "", "video/webm", false, "deu-sd-webm"},
		{"video beats audio", []Recording{mp3, mp4}, "", "", false, "deu-mp4"},
		{"requested audio beats video", []Recording{mp4, mp3}, "", "audio/mpeg", false, "deu-mp3"},
		{"requested language is kept", []Recording{engMp4, webm}, "eng", "", false, "eng-mp4"},
		{"requested language replaces original", []Recording{webm, engMp4}, "eng", "", false, "eng-mp4"},
		{"fallback to original language", []Recording{mp4}, "eng", "", false, "deu-mp4"},
		{"other languages are ignored", []Recording{engMp4}, "", "", false, ""},
		{"subtitles don't replace video", []Recording{mp4, engVtt}, "eng", "", false, "deu-mp4"},
		{"subtitles only are skipped", []Recording{engVtt}, "eng", "", false, ""},
		{"subtitles on request", []Recording{mp4, engVtt}, "eng", "text/vtt", false, "eng-vtt"},
		{"single language beats multi language", []Recording{multi, mp4}, "", "", false, "deu-mp4"},
		{"multi language video beats audio", []Recording{engMp3, multi}, "eng", "", false, "multi-webm"},
		{"HD only", []Recording{sdWebm, mp3}, "", "", true, ""},
		{"unknown MIME", []Recording{rec("x", "deu", "image/png", 0)}, "", "", false, ""},
		{"nothing available", nil, "", "", false, ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := selectRecording(test.recordings, "deu", test.language, test.mime, test.hd)
			if ok != (test.want != "") || got.RecordingURL != test.want {
				t.Errorf("got %q (%t); want %q", got.RecordingURL, ok, test.want)
			}
		})
	}
}

func TestExtensionsComplete(t *testing.T) {
	for _, m := range preferredMimeTypes {
		if extensionForMimeTypes[m] == "" {
			t.Errorf("no file extension for %s", m)
		}
	}
}
