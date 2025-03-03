sync3c
======

[![Latest Release](https://img.shields.io/github/release/muesli/sync3c.svg)](https://github.com/muesli/sync3c/releases)
[![GoDoc](https://godoc.org/github.com/golang/gddo?status.svg)](https://godoc.org/github.com/muesli/sync3c)
[![Build Status](https://github.com/muesli/sync3c/workflows/build/badge.svg)](https://github.com/muesli/sync3c/actions)
[![Go ReportCard](https://goreportcard.com/badge/muesli/sync3c)](https://goreportcard.com/report/muesli/sync3c)

A little tool to sync/download media from https://media.ccc.de

Finds the best available quality of a talk and only downloads that version. It will download each talk in its original language, unless you specify your own preferred language (-language). It will fallback to the original language version if there's no translation available.

Per default it will download all talks from all conferences. Be careful, this will fetch and store several hundred GiB of videos over the network. It's probably a good idea to pass in the name (-name) of a conference you're interested in.

If you don't specify a download destination (-destination) everything will be stored in a folder named "downloads" in your current working directory.

It will create sub-directories for each conference within that destination and will name downloaded files following this schema: "{author} - {title} ({subtitle}) {translation}.ext". If that file already exists, it will skip the download. Unfinished downloads are stored with a `.part` extension (plus a small `.part.json` file describing them) and will be resumed the next time you run sync3c.

If an event can't be downloaded, sync3c reports the error, continues with the next one and finally exits with a non-zero status.

## Installation

### Packages & Installers

- Arch Linux: [sync3c](https://aur.archlinux.org/packages/sync3c/)
- [Binaries](https://github.com/muesli/sync3c/releases) for Linux, macOS & Windows

### From Source

Make sure you have a working Go environment. Follow the [Go install instructions](https://golang.org/doc/install.html).

To install sync3c, simply run:

    go install github.com/muesli/sync3c@latest

To compile it from source:

    git clone https://github.com/muesli/sync3c.git
    cd sync3c
    go build

## Usage

#### List all available conferences
```
$ $GOPATH/bin/sync3c list
Conference: 33c3 (33C3: works for me)
Conference: ds2015 (Datenspuren 2015)
Conference: eh16 (Easterhegg 2016)
Conference: 32c3 (32C3: gated communities)
...
```

#### Download all talks from all conferences, best available quality & original language only
```
$ $GOPATH/bin/sync3c -destination /my/downloads
Conference: 33c3 (33C3: works for me)
Event: Bonsai Kitten waren mir lieber - Rechte Falschmeldungen in sozialen Netzwerken - Auf der Hoaxmap werden seit vergangenem Febru...
        Found video (video/mp4, deu): 34 minutes, 1920x1080 (HD: true, 313MiB) https://api.media.ccc.de/public/recordings/13601
        Found other/audio (audio/mpeg, deu): 33 minutes (HD: false, 31MiB) https://api.media.ccc.de/public/recordings/13797
        Found other/audio (audio/opus, deu): 33 minutes (HD: false, 24MiB) https://api.media.ccc.de/public/recordings/13834
Selected video (video/mp4, deu): 34 minutes, 1920x1080 (HD: true, 313MiB) https://api.media.ccc.de/public/recordings/13601

Downloading: http://cdn.media.ccc.de/congress/2016/h264-hd/33c3-8288-deu-Bonsai_Kitten_waren_mir_lieber_-_Rechte_Falschmeldungen_in_sozialen_Netzwerken.mp4
Rechte Falschmeldungen-in-sozialen-Netzwerken (...).mp4  313.75 MiB / 313.75 MiB [#################################################] 100.00%
```

#### Download all talks from a specific conference, best available quality & original language only
```
$ $GOPATH/bin/sync3c -name eh16 -destination /my/downloads
Conference: eh16 (Easterhegg 2016)
...
```

#### Download all talks, best available quality for a specific language, with fallback to original language
```
$ $GOPATH/bin/sync3c -language eng -destination /my/downloads
...
```

#### Download HD recordings only
```
$ $GOPATH/bin/sync3c -hd -destination /my/downloads
...
```

#### Prefer a specific MIME type
```
$ $GOPATH/bin/sync3c -mime video/mp4 -destination /my/downloads
...
```

Subtitles are only downloaded if you ask for them, e.g. with `-mime text/vtt`.

#### Use a different media source
```
$ $GOPATH/bin/sync3c -source media.freifunk.net ...
...
```

Enjoy the great content!
