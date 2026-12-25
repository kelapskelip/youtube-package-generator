# youtube-package-generator

The last manual step of a full-album upload is the paperwork: a title that
fits, a description whose chapter timestamps actually line up with the
songs, the numbered list your thumbnail needs, and matching text for the
promo Short. This tool writes all of it from one tracklist file, so the
numbers are computed once and stay consistent everywhere.

## Download

Prebuilt binaries for Windows, macOS, and Linux are on the
[Releases page](https://github.com/kelapskelip/youtube-package-generator/releases).
Download the one for your system, and verify it against `sha256sums.txt`
if you like. No installer, no runtime — it is a single static binary.

Prefer building it yourself? With Go installed:

```sh
go build -o youtube-package-generator .
```

## Usage

Write a tracklist, one song per line. Durations are enough — chapter
start times are accumulated for you:

```text
# tracks.txt
Senja di Pelabuhan | 4:32
Rindu yang Tertinggal | 5:01
Kopi Terakhir | 3:47
Pulang Sebelum Hujan | 4:15
```

Then generate the package:

```sh
youtube-package-generator --artist "Nadia Prameswari" --album "Senja di Pelabuhan" --tracks tracks.txt --out upload-package
```

That produces:

| File | What it is for |
| --- | --- |
| `title.txt` | Video title naming the lead tracks, kept within YouTube's 100-character limit |
| `description.txt` | Description with timestamped chapters starting at `00:00` |
| `tracklist.txt` | Plain numbered song list, ready to feed a thumbnail generator |
| `shorts-title.txt` | Promo Short title featuring one chosen track |
| `shorts-description.txt` | Short description with a `[PASTE FULL ALBUM LINK HERE]` placeholder and the song list |
| `upload-checklist.txt` | The upload order: full video first, then paste its link into the Short description, then the Short |

For the example above, `description.txt` starts like this:

```text
Nadia Prameswari — Senja di Pelabuhan (Full Album 2026)

Tracklist:
00:00 1. Senja di Pelabuhan
04:32 2. Rindu yang Tertinggal
09:33 3. Kopi Terakhir
13:20 4. Pulang Sebelum Hujan
```

## Tracklist format

Two line shapes are accepted, and they can be mixed:

- `Song Title | 4:32` — a duration (`m:ss`, or `h:mm:ss` for long tracks).
  The next chapter starts where this one ends.
- `00:00 Song Title` — an explicit start time (`0:00:00` also works).
  The first track must start at `00:00`, and starts must keep increasing.

Blank lines and lines starting with `#` are ignored, and leading numbering
(`1. Song Title | 4:32`) is stripped. Anything unparseable stops the run
with the offending line number instead of silently producing wrong chapters.

## Options

```text
--artist string     artist name (required)
--album string      album name, used in the description heading
--year int          year shown in the title (default: current year)
--tracks string     path to the tracklist file (required)
--out string        output directory (default "youtube-package")
--highlight int     lead tracks named in the title (default 3)
--short-track int   track number the promo Short features (default 1)
--credit string     credit line appended to both descriptions
--slow-mo           add a SLOW MO suffix to the title
--force             overwrite files already in the output directory
--version           print the version and exit
```

Existing files in the output directory are left untouched unless `--force`
is passed, so a package you already edited by hand is never clobbered by
accident.

## Where it fits

This is the paperwork end of a small chain of single-purpose tools:
download the album, render the video, build the thumbnail from
`tracklist.txt`, clip the promo Short, then paste from this package.
Each step stays a separate binary you can run — or skip — on its own.

## License

MIT. See [LICENSE](LICENSE).
