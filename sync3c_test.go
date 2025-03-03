package main

import "testing"

func TestPriorityForMimeType(t *testing.T) {
	tests := []struct {
		name             string
		mime             string
		preferredMime    string
		expectedPriority int
	}{
		{
			name:             "default priority",
			mime:             "video/mp4",
			expectedPriority: 1,
		},
		{
			name:             "preferred MIME has highest priority",
			mime:             "video/mp4",
			preferredMime:    "video/mp4",
			expectedPriority: 0,
		},
		{
			name:             "other MIME is shifted behind preferred MIME",
			mime:             "video/webm",
			preferredMime:    "video/mp4",
			expectedPriority: 1,
		},
		{
			name:             "unknown MIME is rejected",
			mime:             "image/png",
			preferredMime:    "video/mp4",
			expectedPriority: -1,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			priority := priorityForMimeType(test.mime, test.preferredMime)
			if priority != test.expectedPriority {
				t.Fatalf("priorityForMimeType(%q, %q) = %d; want %d",
					test.mime, test.preferredMime, priority, test.expectedPriority)
			}
		})
	}
}

func TestShorten(t *testing.T) {
	if got := shorten("äöüäöü", 5); got != "äö..." {
		t.Errorf("got %q", got)
	}
	if got := shorten("äöüäö", 5); got != "äöüäö" {
		t.Errorf("got %q", got)
	}
}
