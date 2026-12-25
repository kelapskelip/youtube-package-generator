// youtube-package-generator turns an album tracklist into a ready-to-paste
// YouTube upload package: video title, timestamped description chapters, a
// plain numbered tracklist for thumbnails, promo Short text, and an upload
// checklist. It is a single static binary with no dependencies.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const version = "v1.0.0"

// YouTube rejects titles longer than 100 characters.
const maxTitleLength = 100

type track struct {
	title string
	start int // seconds from the beginning of the album
}

type options struct {
	artist     string
	album      string
	year       int
	tracksFile string
	outDir     string
	highlight  int
	shortTrack int
	credit     string
	slowMo     bool
	force      bool
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	opts, err := parseFlags(args)
	if err != nil {
		return err
	}

	tracks, err := readTracklist(opts.tracksFile)
	if err != nil {
		return err
	}
	if opts.shortTrack < 1 || opts.shortTrack > len(tracks) {
		return fmt.Errorf("--short-track %d is out of range: the tracklist has %d track(s)", opts.shortTrack, len(tracks))
	}

	title, trimmed := buildTitle(opts, tracks)
	if trimmed {
		fmt.Fprintf(os.Stderr, "Warning: title was trimmed to fit YouTube's %d-character limit.\n", maxTitleLength)
	}
	shortsTitle, shortsTrimmed := buildShortsTitle(opts, tracks[opts.shortTrack-1])
	if shortsTrimmed {
		fmt.Fprintf(os.Stderr, "Warning: Shorts title was trimmed to fit YouTube's %d-character limit.\n", maxTitleLength)
	}

	files := []struct {
		name    string
		content string
	}{
		{"title.txt", title + "\n"},
		{"description.txt", buildDescription(opts, tracks)},
		{"tracklist.txt", buildTracklist(tracks)},
		{"shorts-title.txt", shortsTitle + "\n"},
		{"shorts-description.txt", buildShortsDescription(opts, tracks)},
		{"upload-checklist.txt", buildChecklist(opts)},
	}

	if err := writePackage(opts.outDir, files, opts.force); err != nil {
		return err
	}

	fmt.Printf("Wrote %d files to %s:\n", len(files), opts.outDir)
	for _, f := range files {
		fmt.Println("  " + f.name)
	}
	fmt.Printf("\nTitle (%d chars): %s\n", utf8.RuneCountInString(title), title)
	return nil
}

func parseFlags(args []string) (options, error) {
	var opts options
	var showVersion bool

	fs := flag.NewFlagSet("youtube-package-generator", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&opts.artist, "artist", "", "artist name (required)")
	fs.StringVar(&opts.album, "album", "", "album name (optional, used in the description)")
	fs.IntVar(&opts.year, "year", time.Now().Year(), "year shown in the title")
	fs.StringVar(&opts.tracksFile, "tracks", "", "path to the tracklist file (required)")
	fs.StringVar(&opts.outDir, "out", "youtube-package", "output directory")
	fs.IntVar(&opts.highlight, "highlight", 3, "how many lead tracks to name in the title")
	fs.IntVar(&opts.shortTrack, "short-track", 1, "track number the promo Short features (1-based)")
	fs.StringVar(&opts.credit, "credit", "", "optional credit line added to the descriptions")
	fs.BoolVar(&opts.slowMo, "slow-mo", false, "add a SLOW MO suffix to the title")
	fs.BoolVar(&opts.force, "force", false, "overwrite existing files in the output directory")
	fs.BoolVar(&showVersion, "version", false, "print the version and exit")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `youtube-package-generator %s

Turn an album tracklist into a ready-to-paste YouTube upload package:
video title, timestamped description chapters, a plain numbered tracklist
for thumbnails, promo Short text, and an upload checklist.

Usage:
  youtube-package-generator --artist "Artist Name" --tracks tracks.txt [options]

Tracklist format (one track per line, blank lines and # comments ignored):
  Song Title | 4:32        duration; chapter starts are computed for you
  00:00 Song Title         explicit start time (0:00:00 also works)

Options:
`, version)
		fs.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
Example:
  youtube-package-generator --artist "Nadia Prameswari" --album "Senja di Pelabuhan" --tracks tracks.txt --out upload-package
`)
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			os.Exit(0)
		}
		return opts, err
	}
	if showVersion {
		fmt.Println("youtube-package-generator", version)
		os.Exit(0)
	}
	if fs.NArg() > 0 {
		return opts, fmt.Errorf("unexpected argument %q (see --help)", fs.Arg(0))
	}
	opts.artist = strings.TrimSpace(opts.artist)
	opts.album = strings.TrimSpace(opts.album)
	opts.credit = strings.TrimSpace(opts.credit)
	if opts.artist == "" {
		return opts, fmt.Errorf("--artist is required (see --help)")
	}
	if opts.tracksFile == "" {
		return opts, fmt.Errorf("--tracks is required (see --help)")
	}
	if opts.highlight < 1 {
		return opts, fmt.Errorf("--highlight must be at least 1, got %d", opts.highlight)
	}
	if opts.year < 1900 || opts.year > 9999 {
		return opts, fmt.Errorf("--year must be a four-digit year, got %d", opts.year)
	}
	return opts, nil
}

var (
	// "00:00 Title" or "0:00:00 Title" at the start of a line.
	explicitStartRe = regexp.MustCompile(`^(\d+):([0-5]\d)(?::([0-5]\d))?\s+(.+)$`)
	// Optional leading numbering such as "1. " or "01) ".
	numberingRe = regexp.MustCompile(`^\d{1,3}[.)]\s+`)
)

// readTracklist parses the tracklist file into tracks with start times.
// Each line carries either a duration ("Title | 4:32"), from which starts
// are accumulated, or an explicit start ("00:00 Title").
func readTracklist(path string) ([]track, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("tracklist file not found: %s", path)
		}
		return nil, fmt.Errorf("cannot read tracklist file %s: %w", path, err)
	}

	var tracks []track
	nextStart := 0 // where the next duration-based track begins
	for i, raw := range strings.Split(string(data), "\n") {
		lineNo := i + 1
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = numberingRe.ReplaceAllString(line, "")

		if m := explicitStartRe.FindStringSubmatch(line); m != nil {
			start, err := parseClock(m[1], m[2], m[3])
			if err != nil {
				return nil, fmt.Errorf("line %d: %v", lineNo, err)
			}
			title := strings.TrimSpace(m[4])
			if title == "" {
				return nil, fmt.Errorf("line %d: missing track title after the start time", lineNo)
			}
			if len(tracks) == 0 && start != 0 {
				return nil, fmt.Errorf("line %d: the first track must start at 00:00, got %s", lineNo, formatTimestamp(start))
			}
			if len(tracks) > 0 && start <= tracks[len(tracks)-1].start {
				return nil, fmt.Errorf("line %d: start time %s is not after the previous track's %s", lineNo, formatTimestamp(start), formatTimestamp(tracks[len(tracks)-1].start))
			}
			tracks = append(tracks, track{title: title, start: start})
			nextStart = start
			continue
		}

		if idx := strings.LastIndex(line, "|"); idx >= 0 {
			title := strings.TrimSpace(line[:idx])
			durationText := strings.TrimSpace(line[idx+1:])
			if title == "" {
				return nil, fmt.Errorf("line %d: missing track title before '|'", lineNo)
			}
			duration, err := parseDuration(durationText)
			if err != nil {
				return nil, fmt.Errorf("line %d: %v", lineNo, err)
			}
			tracks = append(tracks, track{title: title, start: nextStart})
			nextStart += duration
			continue
		}

		return nil, fmt.Errorf("line %d: cannot parse %q; use \"Title | 4:32\" or \"00:00 Title\"", lineNo, line)
	}

	if len(tracks) == 0 {
		return nil, fmt.Errorf("tracklist %s is empty: no tracks found", path)
	}
	return tracks, nil
}

// parseClock converts the captured groups of an explicit start time
// (minutes:seconds or hours:minutes:seconds) to total seconds.
func parseClock(a, b, c string) (int, error) {
	first, _ := strconv.Atoi(a)
	second, _ := strconv.Atoi(b)
	if c == "" {
		return first*60 + second, nil
	}
	if second > 59 {
		return 0, fmt.Errorf("invalid start time %s:%s:%s", a, b, c)
	}
	third, _ := strconv.Atoi(c)
	return first*3600 + second*60 + third, nil
}

// parseDuration parses "4:32" or "1:04:32" into seconds.
func parseDuration(text string) (int, error) {
	parts := strings.Split(text, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, fmt.Errorf("invalid duration %q; use m:ss or h:mm:ss", text)
	}
	total := 0
	for i, part := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || n < 0 {
			return 0, fmt.Errorf("invalid duration %q; use m:ss or h:mm:ss", text)
		}
		if i > 0 && n > 59 {
			return 0, fmt.Errorf("invalid duration %q: minutes and seconds must be under 60", text)
		}
		total = total*60 + n
	}
	if total == 0 {
		return 0, fmt.Errorf("duration %q is zero; every track needs a positive duration", text)
	}
	return total, nil
}

// formatTimestamp renders seconds the way YouTube chapters expect:
// mm:ss under an hour, h:mm:ss from an hour up.
func formatTimestamp(seconds int) string {
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

func titleSuffix(opts options) string {
	suffix := fmt.Sprintf(" || FULL ALBUM %d", opts.year)
	if opts.slowMo {
		suffix += " SLOW MO"
	}
	return suffix
}

// buildTitle names the lead tracks in the title, dropping trailing ones
// (and finally shortening a single long track name) until it fits
// YouTube's 100-character limit.
func buildTitle(opts options, tracks []track) (string, bool) {
	prefix := strings.ToUpper(opts.artist)
	suffix := titleSuffix(opts)
	count := opts.highlight
	if count > len(tracks) {
		count = len(tracks)
	}
	trimmed := false
	for count >= 1 {
		names := make([]string, count)
		for i := 0; i < count; i++ {
			names[i] = strings.ToUpper(tracks[i].title)
		}
		title := prefix + " - " + strings.Join(names, " - ") + suffix
		if utf8.RuneCountInString(title) <= maxTitleLength {
			return title, trimmed
		}
		trimmed = true
		count--
	}
	// Even one track name is too long: shorten it with an ellipsis.
	room := maxTitleLength - utf8.RuneCountInString(prefix+" - "+suffix) - 1 // room for "…"
	name := []rune(strings.ToUpper(tracks[0].title))
	if room < 1 {
		room = 1
	}
	if len(name) > room {
		name = name[:room]
	}
	return prefix + " - " + strings.TrimSpace(string(name)) + "…" + suffix, true
}

func buildShortsTitle(opts options, featured track) (string, bool) {
	prefix := strings.ToUpper(opts.artist)
	suffix := fmt.Sprintf(" || FULL ALBUM %d #shorts", opts.year)
	title := prefix + " - " + strings.ToUpper(featured.title) + suffix
	if utf8.RuneCountInString(title) <= maxTitleLength {
		return title, false
	}
	room := maxTitleLength - utf8.RuneCountInString(prefix+" - "+suffix) - 1
	name := []rune(strings.ToUpper(featured.title))
	if room < 1 {
		room = 1
	}
	if len(name) > room {
		name = name[:room]
	}
	return prefix + " - " + strings.TrimSpace(string(name)) + "…" + suffix, true
}

func albumHeading(opts options) string {
	if opts.album != "" {
		return fmt.Sprintf("%s — %s (Full Album %d)", opts.artist, opts.album, opts.year)
	}
	return fmt.Sprintf("%s — Full Album %d", opts.artist, opts.year)
}

func buildDescription(opts options, tracks []track) string {
	var b strings.Builder
	b.WriteString(albumHeading(opts) + "\n\n")
	b.WriteString("Tracklist:\n")
	for i, t := range tracks {
		fmt.Fprintf(&b, "%s %d. %s\n", formatTimestamp(t.start), i+1, t.title)
	}
	if opts.credit != "" {
		b.WriteString("\n" + opts.credit + "\n")
	}
	return b.String()
}

// buildTracklist is the plain numbered list thumbnail tools consume.
func buildTracklist(tracks []track) string {
	var b strings.Builder
	for i, t := range tracks {
		fmt.Fprintf(&b, "%d. %s\n", i+1, t.title)
	}
	return b.String()
}

func buildShortsDescription(opts options, tracks []track) string {
	var b strings.Builder
	b.WriteString(albumHeading(opts) + "\n\n")
	b.WriteString("Full album: [PASTE FULL ALBUM LINK HERE]\n\n")
	b.WriteString("Tracklist:\n")
	for i, t := range tracks {
		fmt.Fprintf(&b, "%d. %s\n", i+1, t.title)
	}
	if opts.credit != "" {
		b.WriteString("\n" + opts.credit + "\n")
	}
	return b.String()
}

func buildChecklist(opts options) string {
	return fmt.Sprintf(`Upload checklist — %s

1. Upload the full-album video first.
   Title: title.txt
   Description: description.txt (chapters are already timestamped)
   Thumbnail: build it from tracklist.txt
2. Copy the full-album video link once it is published.
3. Open shorts-description.txt and replace [PASTE FULL ALBUM LINK HERE]
   with that link.
4. Upload the promo Short.
   Title: shorts-title.txt
   Description: shorts-description.txt
5. Double-check both titles and the chapter timestamps on the live pages.
`, albumHeading(opts))
}

func writePackage(outDir string, files []struct {
	name    string
	content string
}, force bool) error {
	if !force {
		var existing []string
		for _, f := range files {
			if _, err := os.Stat(filepath.Join(outDir, f.name)); err == nil {
				existing = append(existing, f.name)
			}
		}
		if len(existing) > 0 {
			return fmt.Errorf("%s already contains %s; pass --force to overwrite", outDir, strings.Join(existing, ", "))
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("cannot create output directory %s: %w", outDir, err)
	}
	for _, f := range files {
		path := filepath.Join(outDir, f.name)
		if err := os.WriteFile(path, []byte(f.content), 0o644); err != nil {
			return fmt.Errorf("cannot write %s: %w", path, err)
		}
	}
	return nil
}
