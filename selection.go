package main

import "strings"

var (
	preferredMimeTypes = []string{"video/webm", "video/mp4", "video/ogg", "audio/ogg", "audio/opus", "audio/mpeg", "application/x-subrip", "text/vtt"}

	extensionForMimeTypes = map[string]string{
		"video/webm":           "webm",
		"video/mp4":            "mp4",
		"video/ogg":            "ogm",
		"audio/ogg":            "ogg",
		"audio/opus":           "opus",
		"audio/mpeg":           "mp3",
		"application/x-subrip": "srt",
		"text/vtt":             "vtt",
	}
)

// priorityForMimeType returns the rank of a MIME type (lower is better), or -1
// if it is unknown.
func priorityForMimeType(mime, preferredMime string) int {
	mime = strings.ToLower(mime)
	preferredMime = strings.ToLower(preferredMime)

	if preferredMime != "" && mime == preferredMime {
		return 0
	}

	for i, v := range preferredMimeTypes {
		if mime == v {
			if preferredMime != "" {
				return i + 1
			}
			return i
		}
	}

	return -1
}

func isSubtitle(mime string) bool {
	mime = strings.ToLower(mime)
	return mime == "application/x-subrip" || mime == "text/vtt"
}

// hasLanguage reports whether a recording's language contains lang. Recordings
// with several audio tracks use a combined language such as "deu-eng".
func hasLanguage(recording, lang string) bool {
	if strings.EqualFold(recording, lang) {
		return true
	}
	for _, l := range strings.Split(recording, "-") {
		if lang != "" && strings.EqualFold(l, lang) {
			return true
		}
	}
	return false
}

// selectRecording picks the best recording. In order of importance, it prefers
// the requested language over the original one, the requested MIME type, video
// over audio, a higher resolution, a single-language recording over one with
// several audio tracks, and finally the order of preferredMimeTypes.
//
// Subtitles are only considered if their MIME type was explicitly requested.
func selectRecording(recordings []Recording, originalLanguage, language, mimeType string, hdOnly bool) (Recording, bool) {
	var best Recording
	var bestRank []int64

	for _, m := range recordings {
		requested := language != "" && hasLanguage(m.Language, language)
		if !requested && !hasLanguage(m.Language, originalLanguage) {
			continue
		}
		if hdOnly && !m.HighQuality {
			continue
		}
		prio := priorityForMimeType(m.MimeType, mimeType)
		if prio < 0 || m.RecordingURL == "" {
			continue
		}
		preferredMime := mimeType != "" && strings.EqualFold(m.MimeType, mimeType)
		if isSubtitle(m.MimeType) && !preferredMime {
			continue
		}

		wanted := originalLanguage
		if requested {
			wanted = language
		}
		rank := []int64{
			boolToInt(requested),
			boolToInt(preferredMime),
			boolToInt(strings.HasPrefix(strings.ToLower(m.MimeType), "video/")),
			m.Width,
			boolToInt(strings.EqualFold(m.Language, wanted)),
			int64(-prio),
		}
		if bestRank == nil || higherRank(rank, bestRank) {
			best, bestRank = m, rank
		}
	}

	return best, bestRank != nil
}

func boolToInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// higherRank compares two ranks of equal length lexicographically.
func higherRank(a, b []int64) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
