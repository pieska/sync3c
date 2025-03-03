package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/kennygrant/sanitize"
	"github.com/olekukonko/tablewriter"
)

var (
	downloadPath string
	hdOnly       bool
	name         string
	language     string
	mimeType     string
	source       string
)

// Conference represents a single conference
type Conference struct {
	Acronym        string `json:"acronym"`
	AspectRatio    string `json:"aspect_ratio"`
	ImagesURL      string `json:"images_url"`
	LogoURL        string `json:"logo_url"`
	RecordingsURL  string `json:"recordings_url"`
	ScheduleURL    string `json:"schedule_url"`
	Slug           string `json:"slug"`
	Title          string `json:"title"`
	UpdatedAt      string `json:"updated_at"`
	URL            string `json:"url"`
	WebgenLocation string `json:"webgen_location"`
}

// Conferences is a list of conferences
type Conferences struct {
	Conferences []Conference `json:"conferences"`
}

// ByTitle implements sort.Interface based on the Title field.
type ByTitle []Conference

func (a ByTitle) Len() int           { return len(a) }
func (a ByTitle) Less(i, j int) bool { return a[i].Title < a[j].Title }
func (a ByTitle) Swap(i, j int)      { a[i], a[j] = a[j], a[i] }

func findConferences(url string) (Conferences, error) {
	ci := Conferences{}
	err := getJSON(url, &ci)
	return ci, err
}

func listConferences() error {
	ci, err := findConferences(fmt.Sprintf("https://api.%s/public/conferences", source))
	if err != nil {
		return err
	}

	sort.Sort(ByTitle(ci.Conferences))

	table := tablewriter.NewWriter(os.Stdout)
	table.SetHeader([]string{"Conference", "Title"})
	table.SetBorders(tablewriter.Border{Left: false, Top: false, Right: false, Bottom: false})
	table.SetAlignment(tablewriter.ALIGN_LEFT)
	table.SetAutoWrapText(false)

	for _, v := range ci.Conferences {
		table.Append([]string{v.Acronym, v.Title})
	}
	table.Render()
	return nil
}

// shorten truncates s to at most max characters.
func shorten(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-3]) + "..."
}

// describeRecording returns a human-readable summary of a recording.
func describeRecording(m Recording) string {
	kind, resolution := "other/audio", ""
	if m.Width != 0 {
		kind, resolution = "video", fmt.Sprintf(", %dx%d", m.Width, m.Height)
	}
	return fmt.Sprintf("%s (%s, %s): %d minutes%s (HD: %t, %dMiB) %s",
		kind, m.MimeType, m.Language, m.Length/60, resolution, m.HighQuality, m.Size, m.URL)
}

func printRecordings(recordings []Recording) {
	for _, m := range recordings {
		fmt.Println("\tFound", describeRecording(m))
		if priorityForMimeType(m.MimeType, "") < 0 {
			fmt.Println("\tUnknown mimetype encountered, skipping:", m.MimeType)
		}
	}
}

func syncEvent(c Conference, e Event) error {
	desc := shorten(strings.Replace(sanitize.HTML(e.Description), "\n", "", -1), 48)
	if len(desc) > 0 {
		desc = " - " + desc
	}
	fmt.Printf("Event: %s%s\n", e.Title, desc)

	media, err := findMedia(e.URL)
	if err != nil {
		return err
	}
	if len(media.Recordings) == 0 {
		fmt.Println("No recordings found for this event. Skipping!")
		return nil
	}
	printRecordings(media.Recordings)

	recording, ok := selectRecording(media.Recordings, e.OriginalLanguage, language, mimeType, hdOnly)
	if !ok {
		fmt.Println("Could not find any desired version of this event, sorry. Skipping!")
		return nil
	}
	fmt.Println("Selected", describeRecording(recording))

	if err := download(c, e, recording); err != nil {
		return err
	}

	fmt.Println()
	return nil
}

// syncConferences downloads all matching conferences. Failures of single
// conferences or events are reported, but don't stop the remaining downloads.
func syncConferences() error {
	ci, err := findConferences(fmt.Sprintf("https://api.%s/public/conferences", source))
	if err != nil {
		return err
	}

	found := false
	failures := 0
	for _, c := range ci.Conferences {
		if len(name) > 0 && name != strings.ToLower(c.Acronym) {
			continue
		}
		fmt.Printf("Conference: %s (%s)\n", c.Acronym, c.Title)
		found = true

		events, err := findEvents(c.URL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: conference %s: %v\n", c.Acronym, err)
			failures++
			continue
		}

		for _, e := range events.Events {
			if err := syncEvent(c, e); err != nil {
				fmt.Fprintf(os.Stderr, "\nError: event %s: %v\n", e.Title, err)
				failures++
			}
		}
	}

	if !found {
		fmt.Println("Couldn't find any conference with acronym", name)
		return nil
	}
	if failures > 0 {
		return fmt.Errorf("%d conferences or events could not be synced", failures)
	}
	fmt.Println("Done.")
	return nil
}

func main() {
	flag.StringVar(&name, "name", "", "download media of a specific conference only (e.g. '33c3')")
	flag.StringVar(&downloadPath, "destination", "./downloads/", "where to store downloaded media")
	flag.BoolVar(&hdOnly, "hd", false, "download HD recordings only")
	flag.StringVar(&language, "language", "", "preferred language if available (eng, deu or fra)")
	flag.StringVar(&mimeType, "mime", "", "preferred MIME type (e.g. video/mp4)")
	flag.StringVar(&source, "source", "media.ccc.de", "source of conferences")
	flag.Parse()

	name = strings.ToLower(name)
	language = strings.ToLower(language)
	mimeType = strings.ToLower(mimeType)
	source = strings.ToLower(source)

	run := syncConferences
	if strings.ToLower(flag.Arg(0)) == "list" {
		run = listConferences
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}
