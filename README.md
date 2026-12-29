![wrtag](https://share.senan.xyz/wrtag.svg)

<h4 align="center">Fast automated music tagging and organisation based on MusicBrainz</h4>

<p align="center">
  <a href="http://hub.docker.com/r/sentriz/wrtag"><img src="https://img.shields.io/docker/pulls/sentriz/wrtag.svg"></a>
  <a href="https://repology.org/project/wrtag/"><img src="https://repology.org/badge/tiny-repos/wrtag.svg"></a>
  <a href="https://github.com/sentriz/wrtag/releases"><img src="https://img.shields.io/github/v/release/sentriz/wrtag.svg"></a>
  <a href="https://web.libera.chat/#wrtag"><img src="https://img.shields.io/badge/libera.chat-%23wrtag-blue.svg"></a>
</p>

---

**wrtag** is similar to music tagging and organisation tools such as [Beets](https://beets.io/) and [MusicBrainz Picard](https://picard.musicbrainz.org/) but aims to be simpler, more composable, and faster.

To describe the general workflow:

1. Input files are provided (existing or new).
2. They are matched with releases in the [MusicBrainz database](https://musicbrainz.org/). This may be done using existing tags or filenames.
3. The files are moved or copied to a user-defined filesystem layout. For example, `My music/Artist name/(Release year) Release name/1. Track title.ext`.
4. The file's tags are updated to match the tags in the MusicBrainz database.
5. Enjoy a clean, consistent, and accurate browsing experience in your music player/server of choice.

# Table of Contents

1. [Features](#features)
2. [Included tools](#included-tools)
   - [Tool `wrtag`](#tool-wrtag)
     - [Importing new music](#importing-new-music)
       - [Guessing tags from filenames](#guessing-tags-from-filenames)
     - [Re-tagging already imported music](#re-tagging-already-imported-music)
     - [Available operations](#available-operations)
   - [Tool `wrtagweb`](#tool-wrtagweb)
     - [API](#api)
     - [Configuration](#configuration)
     - [Options](#options)
   - [Tool `metadata`](#tool-metadata)
3. [Installation](#installation)
4. [Global configuration](#global-configuration)
   - [Options](#options-1)
   - [Format](#format)
     - [CLI arguments](#cli-arguments)
     - [Environment variables](#environment-variables)
     - [Config file](#config-file)
5. [Path format](#path-format)
   - [Basic structure](#basic-structure)
   - [Available template data](#available-template-data)
   - [Helper functions](#helper-functions)
   - [Example formats](#example-formats)
6. [Addons](#addons)
   - [Addon Lyrics](#addon-lyrics)
   - [Addon ReplayGain](#addon-replaygain)
   - [Addon Subprocess](#addon-subprocess)
   - [Addon Music descriptors](#addon-music-descriptors)
7. [Tagging](#tagging)
   - [Tags written](#tags-written)
   - [Tags kept by default](#tags-kept-by-default)
   - [Tag configuration](#tag-configuration)
8. [Notifications](#notifications)
9. [Goals and non-goals](#goals-and-non-goals)

# Features

- Unix-style suite of tools for different use cases, using the same core **wrtag** functionality.
- **Fast** tagging thanks to [Go](https://go.dev/).
- Filesystem organisation of music files, covers, and configurable extra files.
- **Cover fetching** or upgrades from the [Cover Art Archive](https://coverartarchive.org/).
- Care taken to ensure **no orphan** folders are left in the library when moves or copies occur.
- Validation to ensure your library is **always consistent** with no duplicates or unrecognised paths.
- Proper **multi-disc/media** release handling with disc/media numbers and subtitles.
- Safe **concurrent** processing with tree-style filesystem locking.
- Addons for fetching lyrics, calculating [ReplayGain](https://wiki.hydrogenaud.io/index.php?title=ReplayGain_2.0_specification), or any user-defined subprocess.
- Rescanning the library and processing it for new changes in MusicBrainz (`wrtag sync`).
- An optional **web interface** for importing new releases over the network. Allows the user to be notified and confirm details if there is no 100% match found.
- Support for [gazelle-origin](https://github.com/x1ppy/gazelle-origin) files to improve matching from certain sources.
- Support for **Linux**, **macOS**, and **Windows** with static/portable [binaries available](https://github.com/sentriz/wrtag/releases) for each.

# Included tools

## Tool `wrtag`

<img align="right" width="300" src=".github/screenshot-wrtag-copy.png">

The `wrtag` tool is the main command line tool for music organisation. It has subcommands for working on individual folders (e.g. `copy`, `move`), and one for bulk processing (`sync`).

### Importing new music

#### Moving from source

`wrtag` is the main command line tool that works on a single folder and requires an operation such as `move` or `copy`.

For example:

```console
$ wrtag move "Example"                  # tags and moves `Example` into the library defined by the path-format config option
$ wrtag move -dry-run "Example"         # shows move and tag operations without applying them
$ wrtag move -yes "Example"             # use anyway even if low match
$ wrtag move -mbid "abc" -yes "Example" # overwrite matched MusicBrainz release UUID
```

#### Copying from source

If the source files should be left alone, `wrtag` also provides a `copy` operation:

```console
$ wrtag copy -yes "Example"      # copies and tags `Example` into the library, use anyway even if low match
$ wrtag copy -mbid "abc" -yes    # overwrite matched MusicBrainz release UUID even if low match
```

#### Guessing tags from filenames

Enable `-from-filename`, `WRTAG_FROM_FILENAME=true`, or `from-filename true` to fill missing tags before matching. This is useful for untagged or poorly tagged incoming files. Enrichment only changes tags in memory; source files are never written to, and existing tags are never overwritten. `-from-filename` enables four related behaviors:

- **Filename enrichment**: fill missing title, artist, and track number tags from audio filenames.
- **Filename track ordering**: when all tracks in a directory match the same numbered filename pattern (track numbers `1..999`), use those filename track numbers to order tracks before matching, so stale track-number tags don't pair files with the wrong release tracks.
- **Path-derived release tags**: fill missing album, album artist, date, and (for single-artist directories) track artist tags from the configured path-format directory layout.
- **Sibling tag propagation**: when release-level tags (album, album artist, date, label, MusicBrainz IDs, etc.) are present on some tracks but missing on others, fill the missing values when all existing values for that field agree.

The path-derived and sibling-propagation passes can also be enabled independently with `-from-path` (or `from-path true`) and `-propagate-tags` (or `propagate-tags true`) without enabling filename guessing.

Filename enrichment only runs when at least one track in the directory has no title. All files must match the same pattern, and a mixed directory is left untouched. Track-level `ARTIST` and `ARTIST_CREDIT` are never copied from siblings because compilations can vary per track; for single-artist directories (a uniform, non-various-artist `ALBUMARTIST`), missing track `ARTIST` tags are filled from `ALBUMARTIST`. Multi-value album artist fields are propagated together and preserved as multiple values.

Path-derived enrichment recognises the default path layout `<AlbumArtist>/(<Year>) <Album>` relative to the configured path-format root. For example, `/music/Traxman/(2013) Teklife, Volume 3 The Architek/01.21 Buddha Muzik.flac` fills album `Teklife, Volume 3 The Architek`, album artist `Traxman`, artist `Traxman`, and date `2013`. Artist and album artist are only inferred when the release directory is exactly two path components below the path-format root. Directories outside the root (for example `/downloads/(2013) Album`), directories with extra intermediate components, or directories at the root with a single release component only fill album and year from the release directory name and never invent an artist from an arbitrary parent directory. Album directories without a four-digit year still fill album and artist when in the standard layout, but not date. Other layouts such as `Album (2013)` or `[2013] Album` are left untouched. Directories with a multi-artist album artist string (joined with `;`) or `Various Artists` only fill album artist, leaving per-track artists to filenames or existing tags. Year-only dates are sent to MusicBrainz search as year-only values rather than expanded to January 1.

Supported filename patterns, most specific first:

| Pattern | Example | Fills |
| ------- | ------- | ----- |
| `NN - Artist - Title` | `01 - Jeff Mills - Alarms.flac` | track, artist, title |
| `NN Artist - Title` | `01 Jeff Mills - Alarms.flac` | track, artist, title |
| `NN.Total Artist - Title` | `01.21 Jeff Mills - Alarms.flac` | track, artist, title |
| `NN.Total Title` | `01.21 Alarms.flac` | track, title |
| `NN - Title` / `NN. Title` / `NN_Title` | `01 - Alarms.flac` | track, title |
| `Artist - Title` | `Jeff Mills - Alarms.flac` | artist, title |
| `Title by Artist` | `Alarms by Jeff Mills.flac` | title, artist (multiple files with a consistent artist) |
| `NN` / `trackNN` / `track NN` / `track-NN` / `track_NN` | `track01.flac` | track number and fallback title |
| `Title` | `Alarms.flac` | title |

ASCII `-` as well as Unicode en/em dashes and minus signs are accepted as separators. Custom patterns can be added with the stackable `-filename-pattern` flag: use a Go regular expression with named `track`, `artist`, and/or `title` capture groups. Custom patterns are tried before the built-in patterns.

Limitations and ambiguity:

- A single `A - B` filename has no way to tell whether it is `Artist - Title` or `Title - Artist`, so it is treated as `Artist - Title`. Swapped detection only works across multiple files where the artist or title field is constant (for example `Song One - The Artist.flac` and `Song Two - The Artist.flac` are recognised as swapped).
- Separators later in a title are preserved instead of being treated as a trailing tag: `01 - Jeff Mills - Alarms - Pt. 2.flac` fills the full title `Alarms - Pt. 2`.
- `Title by Artist` is only used across multiple files with a consistent artist side, so single files such as `Stand by Me.flac` keep `Stand by Me` as the title.
- `NN.Total` matches wrtag's `path-format` track position/track count shape.
- Numbers inside filenames are only used as track numbers when the filename matches a bounded numbered pattern and the parsed track number is between 1 and 999. Digit-leading titles such as `24K Magic.flac`, `1979.flac`, and `99 Luftballons.flac` are kept as titles, not track numbers.
- If every file already has a title, filename tag enrichment is skipped entirely even if artist or track numbers are missing; numbered filename order is still used for sorting.
- When filenames use mixed conventions within one directory (for example one numbered file and one unnumbered file), enrichment aborts and leaves the directory untouched.

### Re-tagging already imported music

Re-tagging your music can be useful for a few reasons. For example, if your [path-format](#path-format) configuration has changed, or the metadata in the MusicBrainz database has changed.

#### Re-tagging a single release

Since a `move` operation always cleans up the source directory - and is smart about the music already being in place - a re-tag is just a move pointed at some music that is already in place:

```console
# path-format is /my/music/XXX
$ wrtag move "/my/music/Tame Impala/(2010) Innerspeaker"
# now has updated tags, and moved again if needed
```

#### Re-tagging in bulk

Bulk operations are done with the `sync` subcommand. Unlike the `copy` and `move` commands which operate on single releases, the `sync` command works on your already imported and tagged library.

> [!WARNING]
> As the `sync` command is non-interactive, when used incorrectly it can be destructive. Only use `sync` on a library whose contents have been populated by `copy` or `move`.

By default, `sync` recurses through all directories rooted in `path-format` and finds leaf directories. A leaf directory is one that has no sub-folders, and therefore looks like a release. The tracks are read, and if they have a `MUSICBRAINZ_ALBUMID` (e.g., from `copy` or `move`), the release info is fetched from MusicBrainz and the release is re-tagged.

If no `MUSICBRAINZ_ALBUMID` is present, the release is matched as it usually would, and only re-tagged if a high match score is calculated.

```console
$ wrtag sync                          # recurse all releases and re-tag
$ wrtag sync -dry-run                 # show what above would do
$ wrtag sync "/my/music/Tame Impala"  # find all releases in "Tame Impala/" and re-tag those
$ wrtag sync -age-older 24h           # find all releases older than 1 day and re-tag
$ wrtag sync -num-workers 16          # process a maximum of 16 releases at a time
```

### Available operations

The full list of core `wrtag` operations. They can be used in other tools like `wrtagweb` too.

| Name      | Description                                                                                                     |
| --------- | --------------------------------------------------------------------------------------------------------------- |
| `move`    | Moves files from the source to the destination directory.                                                       |
| `copy`    | Copies files from the source to the destination directory.                                                      |
| `reflink` | On supported filesystems, creates a reflink (copy-on-write) clone of a file from the source to the destination. |

## Tool `wrtagweb`

<img align="right" width="300" src=".github/screenshot-wrtagweb.png">

`wrtagweb` is based on the same core functionality as `wrtag`, except it's web-based instead of command line. Instead of importing releases from the command line arguments, new releases are imported over HTTP.

For example, an HTTP client (a custom script, a BitTorrent client "on complete" script, or Soulseek) sends an HTTP request to `wrtagweb`, giving it a new path to import. `wrtagweb` imports it. If there isn't a 100% match, the user is notified. Then, the user can correct the match, reject, or accept anyway.

```mermaid
%%{init: {'theme': 'base', 'themeVariables': { 'fontSize': '26px' }}}%%
flowchart LR
    a["BitTorrent / Soulseek script"] -->
    b["Release added to queue"] -->
    c["User notified if input needed"] -->
    d["Release imported"]
```

### API

Jobs are added to the queue with an HTTP request like `POST <wrtag.host>/op/<copy|move|reflink>` with form value `path=<absolute path to directory>`. Optional form value `mbid=<musicbrainz release URL>` can be supplied if you know your release as well as `confirm` if you really know your release. All of the form values can be sent in the HTML form body along with the `Content-Type` set to `application/x-www-form-urlencoded`, or as URL query parameters.

The external API requires HTTP Basic authentication with `-web-api-key` as the password (no username). The web UI authentication is controlled by `-web-auth`: either `disabled`, or `basic-auth-from-api-key` (the default) which uses the same API key.

> [!WARNING]
> HTTP Basic Authentication is only as secure as the transport layer it runs on. Make sure `wrtagweb` is secured using TLS behind your reverse proxy.

<details>
<summary><b>Examples with <i>cURL</i></b></summary>

```bash
# Copy release from path, attempt to match and tag.
# Requires manual confirmation through the web UI if the match score is insufficient.
curl \
    --request POST \
    --data-urlencode "path=/path/to/the/release" \
    "https://:my-api-key@wrtag.hostname/op/copy"

# Reflink release from path to the destination directory, find the best match, and tag it.
# Bypasses the match score check.
curl \
    --request POST \
    --data-urlencode "path=/path/to/the/release" \
    --data-urlencode "confirm=true" \
    "https://:my-api-key@wrtag.hostname/op/reflink"

# Move release from path using a specific MBID.
# Requires manual confirmation if the file match score is insufficient.
curl \
    --request POST \
    --data-urlencode "path=/path/to/the/release" \
    --data-urlencode "mbid=https://musicbrainz.org/release/d800f372-9673-4edf-8046-8baf79134257" \
    "https://:my-api-key@wrtag.hostname/op/move"

# Copy release from path and force-tag with the supplied MBID.
curl \
    --request POST \
    --data-urlencode "path=/path/to/the/release" \
    --data-urlencode "mbid=https://musicbrainz.org/release/d800f372-9673-4edf-8046-8baf79134257" \
    --data-urlencode "confirm=true" \
    "https://:my-api-key@wrtag.hostname/op/copy"
```

</details>

<details>
<summary><b>Example with <i>Transmission</i></b></summary>

Create a script named `done.sh` or anything you like, and make it executable:
`chmod +x done.sh`

Update your Transmission `settings.json` to reference the new script:

```json
...
"script-torrent-done-enabled": true,
"script-torrent-done-filename": "/scripts/done.sh",
...
```

Edit the script to send a `copy` job with the newly finished torrent. Transmission will set `TR_TORRENT_NAME` to the name/path of the torrent. [See all variables](https://github.com/transmission/transmission/blob/main/docs/Scripts.md#on-torrent-completion)

```bash
#!/bin/sh

curl \
    --request POST \
    --data-urlencode "path=<path to downloads>/$TR_TORRENT_NAME" \
    "https://:<wrtag api key>@<wrtag host>/op/copy"
```

</details>

<details>
<summary><b>Example with <i>qBittorrent</i></b></summary>

Create a script named `done.sh` or anything you like, and make it executable:
`chmod +x done.sh`

Open qBittorrent: `Tools` > `Options` > `Downloads` > `Run external program` > `Run on torrent finished`

Set the path to the above `done.sh` and arguments such as

```
/path/to/done.sh "%L" "%R"
```

Edit done.sh

```bash
#!/bin/sh

echo "category: $1"
echo "path: $2"

[ "$1" != "music" ] && exit

curl \
    --request POST \
    --data-urlencode "path=$2" \
    "https://:<wrtag api key>@<wrtag host>/op/copy"
```

Now any files downloaded to the **music** category will be copied and imported by wrtag.

</details>

<details>
<summary><b>Example with <i>Deluge</i></b></summary>

> TODO

</details>

<details>
<summary><b>Example with <i>slskd</i></b></summary>

Edit your `config.yaml` like this:

```yaml
integration:
  scripts:
    write_tags:
      on:
        - DownloadDirectoryComplete
      run:
        command: "/autotag.sh"
```

And have the executable script `/autotag.sh` with the following torrent. Slskd will have `SLSKD_SCRIPT_DATA` variable as a json string with `localDirectoryName` key being the path of the directory. See the [scripts](https://github.com/slskd/slskd/blob/master/docs/config.md#scripts) documentation and all available [events](https://github.com/slskd/slskd/blob/master/src/slskd/Events/Types/Events.cs).

```bash
#!/usr/bin/bash
download_path=$(echo "${SLSKD_SCRIPT_DATA}" | jq -r .localDirectoryName)

# wget is the only thing available in the slskd container
wget -q -O/dev/null \
    --post-data "path=${download_path}" \
    "https://'':<wrtag api key>@<wrtag host>/op/move"

# if you have curl available then
# curl \
#     --request POST \
#     --data-urlencode "path=${download_path}" \
#     "https://:<wrtag api key>@<wrtag host>/op/move"
```

</details>

### Configuration

Configuration for `wrtagweb` works the same as [Global configuration](#global-configuration). For example, `wrtagweb -web-arg`, `WRTAG_WEB_ARG`, and the global config file is also read.

### Options

<!-- gen with ```go run ./cmd/wrtagweb -h 2>&1 | ./gen-docs | wl-copy``` -->

| CLI argument     | Environment variable  | Config file key | Description                                                                                                      |
| ---------------- | --------------------- | --------------- | ---------------------------------------------------------------------------------------------------------------- |
| -web-api-key     | WRTAG_WEB_API_KEY     | web-api-key     | Key for external API endpoints                                                                                   |
| -web-auth        | WRTAG_WEB_AUTH        | web-auth        | Authentication mode, one of "disabled", "basic-auth-from-api-key" (optional) (default "basic-auth-from-api-key") |
| -web-db-path     | WRTAG_WEB_DB_PATH     | web-db-path     | Path to persistent database path for web interface (optional)                                                    |
| -web-listen-addr | WRTAG_WEB_LISTEN_ADDR | web-listen-addr | Listen address for web interface (optional) (default ":7373")                                                    |
| -web-num-workers | WRTAG_WEB_NUM_WORKERS | web-num-workers | Number of directories to process concurrently (default 4)                                                        |
| -web-public-url  | WRTAG_WEB_PUBLIC_URL  | web-public-url  | Public URL for web interface (optional)                                                                          |

## Tool `metadata`

<img align="right" width="300" src=".github/screenshot-metadata.png">

The metadata tool is a standalone helper program for reading and writing track metadata. It can write multiple tags (each with multiple values) to multiple files in a single invocation.

Since it uses the same tag normalisation as `wrtag` itself, it works well with the `subproc` addon. This allows for custom metadata read and write after the main release process has completed.

### Usage

```console
  $ metadata [<options>] read  <tag>... -- <path>...
  $ metadata [<options>] write ( <tag> <value>... , )... -- <path>...
  $ metadata [<options>] clear <tag>... -- <path>...

  # <tag> is an audio metadata tag key
  # <value> is an audio metadata tag value
  # <path> is path(s) to audio files, dir(s) to find audio files in, or "-" for list audio file paths from stdin
```

### Examples

```console
  $ metadata read -- a.flac b.flac c.flac
  $ metadata read artist title -- a.flac
  $ metadata read -properties -- a.flac
  $ metadata read -properties title length -- a.flac
  $ metadata write album "album name" -- x.flac
  $ metadata write artist "Sensient" , genres "psy" "minimal" "techno" -- dir/*.flac
  $ metadata write artist "Sensient" , genres "psy" "minimal" "techno" -- dir/
  $ metadata clear -- a.flac
  $ metadata clear lyrics artist_credit -- *.flac
  $ find x/ -type f | metadata write artist "Sensient" , album "Blue Neevus" -
  $ find y/ -type f | metadata read artist title -
  $ find y/ -type f -name "*extended*" | metadata read -properties length -
```

For more, see `metadata -h` and `metadata read -h`

# Installation

## Download a release

You can find static/portable binaries (wrtag, wrtagweb, metadata) on the [releases page](https://github.com/sentriz/wrtag/releases) for Windows, macOS, and Linux.

## Build from source

To install from source, install a recent [Go](https://go.dev/) toolchain, clone the repo, and run `go install ./cmd/...` from inside.

For packagers, CGO is _not_ required, so you can build with `CGO_ENABLED=0` to produce a static binary.

## Using Docker

Docker images for many architectures are available on [Docker Hub](https://hub.docker.com/r/sentriz/wrtag) and [GitHub](https://github.com/sentriz/wrtag/pkgs/container/wrtag). The Docker image by default starts `wrtagweb`, but has the `wrtag` tools included too.

If you're using Docker Compose and `wrtagweb`, you can use this `compose.yml` to get started:

```yaml
services:
  wrtag:
    image: sentriz/wrtag
    environment:
      # - PUID=1000 # optional user id for wrtag process
      # - PGID=1000 # optional group id for wrtag process
      - WRTAG_PATH_FORMAT= # required, see "Path format" docs section
      - WRTAG_WEB_API_KEY= # required
      - WRTAG_WEB_LISTEN_ADDR=:80 # required
      - WRTAG_WEB_PUBLIC_URL=https://wrtag.example.com
      - WRTAG_WEB_DB_PATH=/data/wrtag.db
      - WRTAG_LOG_LEVEL=debug
      # add more config options, like mentioned in "Global configuration" docs section
      # - WRTAG_ADDON=...,...
      # - WRTAG_RESEARCH_LINK=...,...
      # or, use the config file if you use wrtag outside the container. make sure to add it to `volumes:` too
      # - WRTAG_CONFIG_PATH=/config
    expose:
      - 80
    volumes:
      - ./data:/data # for the wrtagweb job queue DB
      - /path/to/music:/path/to/music
```

# Global configuration

Global configuration is used by all tools. Any option can be provided with a CLI argument, environment variable, or config file key. See [Format](#format) for more technical details.

### Options

<!-- gen with ```go run ./cmd/wrtag -h 2>&1 | ./gen-docs | wl-copy``` -->

| CLI argument      | Environment variable   | Config file key  | Description                                                                                                                |
| ----------------- | ---------------------- | ---------------- | -------------------------------------------------------------------------------------------------------------------------- |
| -addon            | WRTAG_ADDON            | addon            | Define an addon for extra metadata writing (see [Addons](#addons)) (stackable)                                             |
| -caa-base-url     | WRTAG_CAA_BASE_URL     | caa-base-url     | CoverArtArchive base URL (default "<https://coverartarchive.org/>")                                                        |
| -caa-rate-limit   | WRTAG_CAA_RATE_LIMIT   | caa-rate-limit   | CoverArtArchive rate limit duration                                                                                        |
| -config           | WRTAG_CONFIG           | config           | Print the parsed config and exit                                                                                           |
| -config-path      | WRTAG_CONFIG_PATH      | config-path      | Path to config file (default "$XDG_CONFIG_HOME/wrtag/config")                                                              |
| -cover-max-size   | WRTAG_COVER_MAX_SIZE   | cover-max-size   | Maximum size in B, KiB, MiB, or GiB for fetched cover art (default 8MiB)                                                   |
| -cover-source     | WRTAG_COVER_SOURCE     | cover-source     | Fetch cover art from the given source, "release" or "release-group", in order (stackable) (default release, release-group) |
| -cover-upgrade    | WRTAG_COVER_UPGRADE    | cover-upgrade    | Fetch cover art when "missing" locally, "always" to upgrade local covers, or "never" (default missing)                     |
| -diff-weight      | WRTAG_DIFF_WEIGHT      | diff-weight      | Adjust distance weighting for a tag (0 to ignore) (stackable)                                                              |
| -file-mode        | WRTAG_FILE_MODE        | file-mode        | File mode for destinations files (on Unix-like systems, the default respects current umask) (default 0644)                 |
| -filename-pattern | WRTAG_FILENAME_PATTERN | filename-pattern | Add a filename parsing regex with named track, artist, or title groups, tried before the built-in patterns (stackable)     |
| -from-filename    | WRTAG_FROM_FILENAME    | from-filename    | Guess missing title, artist, and track number tags from audio filenames before matching (also enables -from-path and -propagate-tags, and filename track ordering) |
| -from-path        | WRTAG_FROM_PATH        | from-path        | Derive missing album, album artist, date, and single-artist artist tags from the path-format directory layout before matching |
| -keep-file        | WRTAG_KEEP_FILE        | keep-file        | Define an extra file path or glob pattern to keep when moving/copying to root dir (stackable)                              |
| -log-level        | WRTAG_LOG_LEVEL        | log-level        | Set the logging level (default INFO)                                                                                       |
| -mb-base-url      | WRTAG_MB_BASE_URL      | mb-base-url      | MusicBrainz base URL (default "<https://musicbrainz.org/ws/2/>")                                                           |
| -mb-rate-limit    | WRTAG_MB_RATE_LIMIT    | mb-rate-limit    | MusicBrainz rate limit duration (default 1s)                                                                               |
| -notification-uri | WRTAG_NOTIFICATION_URI | notification-uri | Add a shoutrrr notification URI for an event (see [Notifications](#notifications)) (stackable)                             |
| -path-format      | WRTAG_PATH_FORMAT      | path-format      | Path to root music directory including path format rules (see [Path format](#path-format))                                 |
| -propagate-tags   | WRTAG_PROPAGATE_TAGS   | propagate-tags   | Fill missing release-level tags from sibling tracks when all existing values agree |
| -research-link    | WRTAG_RESEARCH_LINK    | research-link    | Define a helper URL to help find information about an unmatched release (stackable)                                        |
| -score-min        | WRTAG_SCORE_MIN        | score-min        | The minimum score percentage (0-100) required for a MusicBrainz match to be considered valid (default 95)                  |
| -tag-config       | WRTAG_TAG_CONFIG       | tag-config       | Specify tag keep and drop rules when writing new tag revisions (see [Tagging](#tagging)) (stackable)                       |
| -version          | WRTAG_VERSION          | version          | Print the version and exit                                                                                                 |

### Format

### CLI arguments

Just call the command with the CLI argument. For example, `wrtag -some-key "some value"`. For stackable (repeatable) arguments, pass them multiple times. For example, `wrtag -some-key "value 1" -some-key "value 2"`.

> [!NOTE]
> Be aware of the position of global vs command arguments. For example, `wrtag <global options> cmd <cmd options>`. Check `-h` when in doubt.

### Environment variables

Environment variables are prefixed with `WRTAG_` usually. For example, `WRTAG_LOG_LEVEL=info wrtag`. For stackable (repeatable) arguments, join them with a comma (`,`). For example, `WRTAG_ADDON="replaygain,lyrics genius musixmatch"`. If the value of the variable should have a comma, it can be escaped with a backslash. For example, `\,`.

### Config file

The config file can be used instead of CLI arguments or environment variables, but can be overwritten with the `-config-path` CLI argument or `WRTAG_CONFIG_PATH` environment variable.

Note the default config file locations:

| OS      | Path                                             |
| ------- | ------------------------------------------------ |
| Linux   | `$XDG_CONFIG_HOME/wrtag/config`                  |
| Windows | `%AppData%\wrtag\config`                         |
| macOS   | `$HOME/Library/Application Support/wrtag/config` |

The format follows ([flagconf](https://pkg.go.dev/go.senan.xyz/flagconf?utm_source=godoc#hdr-usage)), which looks something like:

```
some-key argument
other-key argument
```

For stackable (repeatable) arguments, provide the same key multiple times. For example:

```
addon replaygain
addon lyrics genius musixmatch
```

See the [example config](./config.example) for more.

# Path format

The `path-format` configuration option defines both the root music directory and the template for organising your music files. This template uses Go's text/template syntax and is populated with MusicBrainz release data.

## Basic structure

In order to minimise potential release conflict, the path format should include at least three path segments:

1. The root music directory (where all your music will be stored).
2. Artist/release organisation (typically artist name and album details).
3. Track naming format (including track numbers and titles).

For example:

```
path-format /music/library/{{ <some artist format> }}/({{ <some release format> }}/{{ <track format> }}
```

This could format a release like:

```
/music/library/Tame Impala/(2010) Innerspeaker/01. It Is Not Meant to Be.flac
/music/library/Tame Impala/(2010) Innerspeaker/02. Desire Be Desire Go.flac
/music/library/Tame Impala/(2010) Innerspeaker/03. Alter Ego.flac
...
```

On Windows, you can use drive letters and backslashes:

```
path-format C:\User\John\Music\{{ <some artist format> }}\({{ <some release format> }}\{{ <track format> }}
```

> [!NOTE]
> Path formats are validated to ensure that all tracks from a release (including multi-disc/media releases) are placed in the same directory. If your format uses `.Media` fields in the directory portion (not just the filename), validation will fail.

## Available template data

The template has access to the following data:

- `.Release` - The full MusicBrainz release object (see [`type Release struct {`](https://github.com/sentriz/wrtag/blob/master/musicbrainz/musicbrainz.go))
- `.Media` - The current disc/media being processed (see [`type Media struct {`](https://github.com/sentriz/wrtag/blob/master/musicbrainz/musicbrainz.go))
  - `.Media.Position` - Media number (1, 2, 3...)
  - `.Media.TrackCount` - Total tracks on this media
  - `.Media.Title` - Media subtitle (if any)
  - `.Media.Format` - Media format (e.g., "CD", "Vinyl")
- `.Track` - The current track being processed (see [`type Track struct {`](https://github.com/sentriz/wrtag/blob/master/musicbrainz/musicbrainz.go))
  - `.Track.Position` - Track number on the media (1, 2, 3...)
  - `.Track.Number` - Track number as string (e.g., "1", "A1" for vinyl)
  - `.Track.Title` - Track title
  - `.Track.Artists` - Track artists
- `.Ext` - The file extension for the current track, including the dot (e.g., ".flac")

## Helper functions

In addition to what's provided by Go [text/template](https://pkg.go.dev/text/template), several helper functions are available to format your paths:

| Function              | Description                                                        | Example                                                             |
| --------------------- | ------------------------------------------------------------------ | ------------------------------------------------------------------- |
| `join`                | Joins strings with a delimiter                                     | `{{ artists .Release.Artists \| join "; " }}`                       |
| `pad0`                | Zero-pads a number to specified width                              | `{{ pad0 2 .Track.Position }}` → "01"                               |
| `sort`                | Sorts a string array                                               | `{{ artists .Release.Artists \| sort }}`                            |
| `the`                 | Moves `A` and `The` to the end of each string in the input         | `{{ artists .Release.Artists \| sort \| the \| join "; " }}`        |
| `safepath`            | Makes a string safe for filesystem use                             | `{{ .Track.Title \| safepath }}`                                    |
| `safepathUnicode`     | Removes illegal characters from filenames while preserving Unicode | `{{ .Track.Title \| safepathUnicode}}`                              |
| `artists`             | Gets artist names from artist credits                              | `{{ artists .Release.Artists }}`                                    |
| `artistsString`       | Formats artists as a string                                        | `{{ artistsString .Track.Artists }}`                                |
| `artistsEn`           | Gets artist names in English locale from artist credits            | `{{ artistsEn .Release.Artists }}`                                  |
| `artistsEnString`     | Formats artists names in English locale as a string                | `{{ artistsEnString .Track.Artists }}`                              |
| `artistsCredit`       | Gets credit names from artist credits                              | `{{ artistsCredit .Release.Artists }}`                              |
| `artistsCreditString` | Formats artist credits as a string                                 | `{{ artistsCreditString .Release.Artists }}`                        |
| `artistsSort`         | Gets sort names from artist credits                                | `{{ artistsSort .Release.Artists \| sort \| join "; " }}`           |
| `artistsSortString`   | Formats artist sort names as a credits                             | `{{ artistsSortString .Release.Artists }}`                          |
| `releaseEn`           | Gets the release title in the English locale                       | `{{ releaseEn .Release \| safepath }}`                              |
| `releaseGroupEn`      | Gets the release group title in the English locale                 | `{{ releaseGroupEn .Release.ReleaseGroup \| safepath }}`            |
| `releaseOrGroupEn`    | Like `releaseEn` but falls back to the release group               | `{{ releaseOrGroupEn .Release \| safepath }}`                       |
| `disambiguation`      | Release and release group disambiguation joined into one string    | `{{ with disambiguation .Release }} ({{ . \| safepath }}){{ end }}` |
| `isCompilation`       | Whether the release group is a compilation                         | `{{ if isCompilation .Release.ReleaseGroup }}...{{ end }}`          |

## Example formats

> [!NOTE]
> If you need help with creating custom path formats, please see the provided playground [here](https://go.dev/play/p/Umqsj5zN1a6)

### The recommended format

Including multi-album artist support, release group year, release group and release disambiguations, disc/media number prefix for multi-media releases, track numbers, total track numbers, artist names if the release is a compilation album, and English-locale names for non-Latin artists and releases:

```
/music/{{ artistsEn .Release.Artists | sort | join "; " | safepath }}/({{ .Release.ReleaseGroup.FirstReleaseDate.Year }}) {{ releaseOrGroupEn .Release | safepath }}{{ with disambiguation .Release }} ({{ . | safepath }}){{ end }}/{{ if gt (len .Release.Media) 1 }}d{{ pad0 2 .Media.Position }} {{ end }}{{ pad0 2 .Track.Position }}.{{ .Media.TrackCount | pad0 2 }} {{ if isCompilation .Release.ReleaseGroup }}{{ artistsEnString .Track.Artists | safepath }} - {{ end }}{{ .Track.Title | safepath }}{{ .Ext }}
```

### A basic format

```
/music/{{ artists .Release.Artists | join "; " | safepath }}/{{ .Release.Title | safepath }}/{{ pad0 2 .Track.Position }} {{ .Track.Title | safepath }}{{ .Ext }}
```

### With year and disambiguation

```
/music/{{ artists .Release.Artists | sort | join "; " | safepath }}/({{ .Release.ReleaseGroup.FirstReleaseDate.Year }}) {{ .Release.Title | safepath }}{{ with disambiguation .Release }} ({{ . | safepath }}){{ end }}/{{ pad0 2 .Track.Position }} {{ .Track.Title | safepath }}{{ .Ext }}
```

### With compilation handling

```
/music/{{ artists .Release.Artists | sort | join "; " | safepath }}/({{ .Release.ReleaseGroup.FirstReleaseDate.Year }}) {{ .Release.Title | safepath }}/{{ pad0 2 .Track.Position }} {{ if isCompilation .Release.ReleaseGroup }}{{ artistsString .Track.Artists | safepath }} - {{ end }}{{ .Track.Title | safepath }}{{ .Ext }}
```

### With track position and total tracks

```
/music/{{ artists .Release.Artists | sort | join "; " | safepath }}/({{ .Release.ReleaseGroup.FirstReleaseDate.Year }}) {{ .Release.Title | safepath }}/{{ pad0 2 .Track.Position }}.{{ .Media.TrackCount | pad0 2 }} {{ .Track.Title | safepath }}{{ .Ext }}
```

### With disc/media number for multi-media releases

```
/music/{{ artists .Release.Artists | sort | join "; " | safepath }}/({{ .Release.ReleaseGroup.FirstReleaseDate.Year }}) {{ .Release.Title | safepath }}/{{ .Media.Position }}-{{ pad0 2 .Track.Position }} {{ .Track.Title | safepath }}{{ .Ext }}
```

# Addons

Addons can be used to fetch/compute additional metadata after the MusicBrainz match has been applied and the files have been tagged.

They are configured as part of the [global configuration](#global-configuration) using a [config format](#format).

For example:

- `$ wrtag -addon "lyrics a b c" -addon "replaygain x y z"`
- `$ WRTAG_ADDON="lyrics a b c,replaygain" wrtag`
- or repeating the `addon` clause in the config file.

## Addon Lyrics

The `lyrics` addon can fetch and embed lyric information from [LRCLib](https://lrclib.net/), [Genius](https://genius.com/), and [Musixmatch](https://www.musixmatch.com/) in your tracks.

The format of the addon config is `lyrics <source>...` where the source is one of `lrclib`, `genius`, or `musixmatch`. For example, `"lyrics lrclib genius"`. Note that sources will be tried in the order they are specified.

LRCLib provides synchronized lyrics (LRC format) when available, which includes timestamps for karaoke-style display in compatible players. If synchronized lyrics are not available, plain lyrics will be used instead.

## Addon ReplayGain

The `replaygain` addon computes and adds [ReplayGain 2.0](https://wiki.hydrogenaud.io/index.php?title=ReplayGain_2.0_specification) information to your files. It is great for normalising the perceived loudness of audio in your tracks.

> [!NOTE]
> The ReplayGain addon requires the [`rsgain`](https://github.com/complexlogic/rsgain) program to available in your `$PATH`

The format of the addon config is `replaygain <opts>...` where opts can be `true-peak` and `force`. If the force option is passed, ReplayGain information is recomputed even if it’s already present in the files.

## Addon Subprocess

The subprocess addon is for running a user-provided program.

> [!NOTE]
> If your subprocess ends up writing tags, for example with the `metadata` command, then you proably want to configure a [`keep` rule](#tag-configuration) for the written tags. Otherwise, wrtag will clear it only for your addon to rewrite it again after every operation.

The format of the addon config is `subproc <path> <args>...`, where `path` is the path to the program, or the program name itself if it’s in your `$PATH`. `args` are extra command line arguments to pass to the program. One of the `args` should be a special placeholder named `<files>`. This will be expanded to the paths to the files that were just processed by `wrtag`.

For example, the addon `"subproc my-program a --b 'c d' <files>"` might call `my-program` with arguments `["a", "--b", "c d", "track 1.flac", "track 2.flac", "track 3.flac"]` after importing a release with 3 tracks.

## Addon Music descriptors

The `musicdesc` addon can calculate and embed music descriptors information using [`streaming_extractor_music`](https://essentia.upf.edu/streaming_extractor_music.html) from [Essentia](https://essentia.upf.edu/index.html).

> [!NOTE]
> The Music descriptors addon requires that `streaming_extractor_music` be available in your `$PATH`. See their [extractors](https://essentia.upf.edu/extractors/) download page.

The format of the addon config is `musicdesc <opts>...` where opts can be only `force`. If the force option is passed, descriptor information is recomputed even if it’s already present in the files.

Tags currently written are

| Tag          | Example Value       |
| ------------ | ------------------- |
| `INITIALKEY` | `C`, `F#`, or `Dbm` |
| `BPM`        | `120.21`            |

# Tagging

During the music tagging process, **wrtag** follows a systematic approach to ensure consistent and accurate metadata

1. **All existing tags are cleared** from the audio files to start with a clean slate
2. **Main tags are written** using data from the MusicBrainz release (see [Tags written](#tags-written))
3. **Default keep tags are preserved** from the original files (see [Tags kept by default](#tags-kept-by-default))
4. **Custom `tag-config` rules are applied** to further customise the final tag set (see [Tag configuration](#tag-configuration))

## Tags written

The `Tag` column's strings are mapped their respective container format if possible. If not, the container format's support for custom tags is used. See [Mapping of Properties to Various Formats](https://taglib.org/api/p_propertymapping.html).

Example track is [America Is Waiting](https://musicbrainz.org/release/3b28412d-8a47-3da9-8331-525947231d50/disc/1#c0b83973-4f74-3200-8411-392630d9c945) from a 2005 remaster of [My Life in the Bush of Ghosts](https://musicbrainz.org/release/3b28412d-8a47-3da9-8331-525947231d50)

> [!NOTE]
> The artist credit names on that release are the same as their main names, so changes where made to make the distinction clear.

| Tag                          | Description                                               | Example Value                                                                                                                                                                                                                |
| ---------------------------- | --------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ALBUM`                      | Release name                                              | `My Life in the Bush of Ghosts`                                                                                                                                                                                              |
| `ALBUMARTIST`                | Release artist as string                                  | `Brian Eno + David Byrne`                                                                                                                                                                                                    |
| `ALBUMARTISTS`               | Release artist names as multi-valued tag                  | `Brian Eno`, `David Byrne`                                                                                                                                                                                                   |
| `ALBUMARTIST_CREDIT`         | Release artist credit as string                           | `Eno + Byrne`                                                                                                                                                                                                                |
| `ALBUMARTISTS_CREDIT`        | Release artist credit names as multi-valued tag           | `Eno`, `Byrne`                                                                                                                                                                                                               |
| `DATE`                       | Release date                                              | `2006-03-27`                                                                                                                                                                                                                 |
| `ORIGINALDATE`               | Original release date                                     | `1981-02-01`                                                                                                                                                                                                                 |
| `MEDIA`                      | Media format                                              | `Enhanced CD`                                                                                                                                                                                                                |
| `LABEL`                      | Record label                                              | `Virgin`                                                                                                                                                                                                                     |
| `CATALOGNUMBER`              | Catalogue number                                          | `BEDBX 1`                                                                                                                                                                                                                    |
| `BARCODE`                    | Release barcode/UPC                                       | `0094633134126`                                                                                                                                                                                                              |
| `COMPILATION`                | Release is by Various Artists                             | `1`                                                                                                                                                                                                                          |
| `RELEASETYPE`                | Release primary and secondary types (multi-valued)        | `album`, `soundtrack`                                                                                                                                                                                                        |
| `TITLE`                      | Track title                                               | `America Is Waiting`                                                                                                                                                                                                         |
| `ARTIST`                     | Track artist as string                                    | `Brian Eno + David Byrne`                                                                                                                                                                                                    |
| `ARTISTS`                    | Track artist names as multi-valued tag                    | `Brian Eno`, `David Byrne`                                                                                                                                                                                                   |
| `ARTIST_CREDIT`              | Track artist credit as string                             | `Eno + Byrne`                                                                                                                                                                                                                |
| `ARTISTS_CREDIT`             | Track artist credit names as multi-valued tag             | `Eno`, `Byrne`                                                                                                                                                                                                               |
| `GENRE`                      | Primary genre                                             | `ambient`                                                                                                                                                                                                                    |
| `GENRES`                     | Genre list as multi-valued tag                            | `ambient`, `art rock`, `electronic`, `experimental`                                                                                                                                                                          |
| `TRACKNUMBER`                | Track number                                              | `1`                                                                                                                                                                                                                          |
| `TRACKTOTAL`                 | Total tracks on disc/media                                | `11`                                                                                                                                                                                                                         |
| `DISCNUMBER`                 | Disc/media number                                         | `1`                                                                                                                                                                                                                          |
| `DISCTOTAL`                  | Total discs/medias in release                             | `2`                                                                                                                                                                                                                          |
| `DISCSUBTITLE`               | Disc/media subtitle                                       | `Bonus Disc`                                                                                                                                                                                                                 |
| `ISRC`                       | International Standard Recording Code                     | `GBAAA0500384`                                                                                                                                                                                                               |
| `REMIXER`                    | Concatenated remixers on the recording                    | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `REMIXERS`                   | multi-valued remixers on the recording                    | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `REMIXER_CREDIT`             | Concatenated remixers on the recording, credited name     | `artist.one, artist.two`                                                                                                                                                                                                     |
| `REMIXERS_CREDIT`            | multi-valued remixers on the recording, credited name     | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_REMIXERID`      | MusicBrainz remixer artist IDs                            | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `PRODUCER`                   | Concatenated producers on the recording                   | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `PRODUCERS`                  | multi-valued producers on the recording                   | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `PRODUCER_CREDIT`            | Concatenated producers on the recording, credited name    | `artist.one, artist.two`                                                                                                                                                                                                     |
| `PRODUCERS_CREDIT`           | multi-valued producers on the recording, credited name    | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_PRODUCERID`     | MusicBrainz producer artist IDs                           | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `CONDUCTOR`                  | Concatenated conductors on the recording                  | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `CONDUCTORS`                 | multi-valued conductors on the recording                  | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `CONDUCTOR_CREDIT`           | Concatenated conductors on the recording, credited name   | `artist.one, artist.two`                                                                                                                                                                                                     |
| `CONDUCTORS_CREDIT`          | multi-valued conductors on the recording, credited name   | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_CONDUCTORID`    | MusicBrainz conductor artist IDs                          | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `COMPOSER`                   | Concatenated composers on the related work                | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `COMPOSERS`                  | multi-valued composers on the related work                | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `COMPOSER_CREDIT`            | Concatenated composers on the related work, credited name | `artist.one, artist.two`                                                                                                                                                                                                     |
| `COMPOSERS_CREDIT`           | multi-valued composers on the related work, credited name | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_COMPOSERID`     | MusicBrainz composer artist IDs                           | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `LYRICIST`                   | Concatenated lyricists on the related work                | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `LYRICISTS`                  | multi-valued lyricists on the related work                | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `LYRICIST_CREDIT`            | Concatenated lyricists on the related work, credited name | `artist.one, artist.two`                                                                                                                                                                                                     |
| `LYRICISTS_CREDIT`           | multi-valued lyricists on the related work, credited name | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_LYRICISTID`     | MusicBrainz lyricist artist IDs                           | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `ARRANGER`                   | Concatenated arrangers on recording/work                  | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `ARRANGERS`                  | multi-valued arrangers on recording/work                  | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `ARRANGER_CREDIT`            | Concatenated arrangers on recording/work, credited name   | `artist.one, artist.two`                                                                                                                                                                                                     |
| `ARRANGERS_CREDIT`           | multi-valued arrangers on recording/work, credited name   | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_ARRANGERID`     | MusicBrainz arranger artist IDs                           | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `ENGINEER`                   | Concatenated engineers on the recording                   | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `ENGINEERS`                  | multi-valued engineers on the recording                   | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `ENGINEER_CREDIT`            | Concatenated engineers on the recording, credited name    | `artist.one, artist.two`                                                                                                                                                                                                     |
| `ENGINEERS_CREDIT`           | multi-valued engineers on the recording, credited name    | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_ENGINEERID`     | MusicBrainz engineer artist IDs                           | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `PERFORMER`                  | Concatenated performers on the recording                  | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `PERFORMERS`                 | multi-valued performers on the recording                  | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `PERFORMER_CREDIT`           | Concatenated performers on the recording, credited name   | `artist.one, artist.two`                                                                                                                                                                                                     |
| `PERFORMERS_CREDIT`          | multi-valued performers on the recording, credited name   | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_PERFORMERID`    | MusicBrainz performer artist IDs                          | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `WRITER`                     | Concatenated writers on the related work                  | `Artist One, Artist Two`                                                                                                                                                                                                     |
| `WRITERS`                    | multi-valued writers on the related work                  | `Artist One`, `Artist Two`                                                                                                                                                                                                   |
| `WRITER_CREDIT`              | Concatenated writers on the related work, credited name   | `artist.one, artist.two`                                                                                                                                                                                                     |
| `WRITERS_CREDIT`             | multi-valued writers on the related work, credited name   | `artist.one`, `artist.two`                                                                                                                                                                                                   |
| `MUSICBRAINZ_WRITERID`       | MusicBrainz writer artist IDs                             | `ff95eb47-41c4-4f7f-a104-cdc30f02e872`, `d4659efb-b8eb-4f03-95e9-f69ce35967a9`                                                                                                                                               |
| `WORK`                       | Titles of the related works                               | `America Is Waiting`                                                                                                                                                                                                         |
| `MUSICBRAINZ_WORKID`         | MusicBrainz work IDs                                      | [`a3b90098-15d0-467e-a6b8-e00c0ec1d93d`](https://musicbrainz.org/work/a3b90098-15d0-467e-a6b8-e00c0ec1d93d)                                                                                                                  |
| `MUSICBRAINZ_ALBUMID`        | MusicBrainz release ID                                    | [`3b28412d-8a47-3da9-8331-525947231d50`](https://musicbrainz.org/release/3b28412d-8a47-3da9-8331-525947231d50)                                                                                                               |
| `MUSICBRAINZ_RELEASEGROUPID` | MusicBrainz release group ID                              | [`0dd5a352-6ae0-3e0d-bf18-bec30e27807d`](https://musicbrainz.org/release-group/0dd5a352-6ae0-3e0d-bf18-bec30e27807d)                                                                                                         |
| `MUSICBRAINZ_ALBUMARTISTID`  | MusicBrainz release artist IDs                            | [`ff95eb47-41c4-4f7f-a104-cdc30f02e872`](https://musicbrainz.org/artist/ff95eb47-41c4-4f7f-a104-cdc30f02e872), [`d4659efb-b8eb-4f03-95e9-f69ce35967a9`](https://musicbrainz.org/artist/d4659efb-b8eb-4f03-95e9-f69ce35967a9) |
| `MUSICBRAINZ_ALBUMCOMMENT`   | MusicBrainz release and release group disambiguation      | `2005 remaster`                                                                                                                                                                                                              |
| `MUSICBRAINZ_TRACKID`        | MusicBrainz recording ID                                  | [`28a9587e-15a1-49d6-b02a-65d29b748ffe`](https://musicbrainz.org/recording/28a9587e-15a1-49d6-b02a-65d29b748ffe)                                                                                                             |
| `MUSICBRAINZ_RELEASETRACKID` | MusicBrainz track ID                                      | [`c0b83973-4f74-3200-8411-392630d9c945`](https://musicbrainz.org/track/c0b83973-4f74-3200-8411-392630d9c945)                                                                                                                 |
| `MUSICBRAINZ_ARTISTID`       | MusicBrainz track artist ID                               | [`ff95eb47-41c4-4f7f-a104-cdc30f02e872`](https://musicbrainz.org/artist/ff95eb47-41c4-4f7f-a104-cdc30f02e872), [`d4659efb-b8eb-4f03-95e9-f69ce35967a9`](https://musicbrainz.org/artist/d4659efb-b8eb-4f03-95e9-f69ce35967a9) |

## Tags kept by default

The following tags are automatically preserved from the original files during the tagging process, if present

- ReplayGain settings
- BPM, Key, Lyrics
- AcoustID identifiers
- Encoder information
- Comments

## Tag configuration

The `tag-config` option allows you to customise which tags are kept or dropped during the tagging process. This option can be used multiple times and supports two operations

- `keep <tag>` - Preserve the specified tag from the original file
- `drop <tag>` - Remove the specified tag from the final output

The option is configured as part of the [global configuration](#global-configuration) using a [config format](#format).

For example:

- `$ wrtag -tag-config "keep CUSTOM_RATING" -tag-config "keep MOOD" -tag-config "drop GENRE"`
- `$ WRTAG_TAG_CONFIG="keep CUSTOM_RATING,keep MOOD,drop GENRE,drop COMMENT"`
- or repeating the `tag-config` clause in the config file

This example configuration would

- Keep any existing `CUSTOM_RATING` and `MOOD` tags from the original files
- Remove `GENRE` tags from the final output (even though **wrtag** normally writes genre information)
- Remove `COMMENT` tags from the final output (overriding the default keep behavior)

# Notifications

Notifications can be used to notify you or another system of events such as importing or syncing. For example, sending an email when user input is needed to import a release. Or notifying your [music server](https://github.com/sentriz/gonic) after a sync has completed.

The possible events are:

| Tool       | Name            | Description                                    |
| ---------- | --------------- | ---------------------------------------------- |
| `wrtagweb` | `complete`      | Executed when a release is imported            |
| `wrtagweb` | `needs-input`   | Executed when a release requires input         |
| `wrtag`    | `sync-complete` | Executed when a sync has completed             |
| `wrtag`    | `sync-error`    | Executed when a sync has completed with errors |

`wrtag` uses [shoutrrr](https://github.com/containrrr/shoutrrr) to provide upstream notifications over SMTP, HTTP, etc.

For example:

- `smtp://username:password@host:port/?from=from@example.com&to=recipient@example.com`
- `generic+https://my.subsonic.com/rest/startScan.view?c=wrtag&v=1.16&u=user&p=password`

See [the shoutrrr documentation](https://containrrr.dev/shoutrrr/v0.8/services/overview/) for the list of providers.

Notifications are configured as part of the [global configuration](#global-configuration). The format is `<eventspec> <shoutrrr uri>`. `eventspec` is a comma-separated list of event names.

For example, `"complete,sync-complete smtp://example.com"`. Multiple eventspec and URIs can be configured by stacking the config option according to the [config format](#format).

# Goals and non-goals

> TODO
