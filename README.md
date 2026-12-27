# usb-tunes

A deliberately simple web page to search YouTube and put the soundtrack of a
video, as an MP3, directly on the USB key plugged into the visitor's computer.
It is built for elderly users (the interface is in French) and for old car
radios and hi-fi systems.

## How it works

- The server searches YouTube and converts the audio with
  [yt-dlp](https://github.com/yt-dlp/yt-dlp) and ffmpeg. It keeps nothing:
  each MP3 is streamed back and its temporary files are removed.
- The page writes the MP3 onto the key through the
  [File System Access API](https://developer.mozilla.org/docs/Web/API/Window/showDirectoryPicker),
  so it needs **desktop Chrome or Edge** and a secure context (HTTPS or
  `localhost`). It also lists the MP3 files of the key and removes them.
- Without a key, or in any other browser (phones included), each song can
  still be downloaded as an MP3 into the Downloads folder.
- Files are made for old players: MP3 CBR 192 kb/s, 44.1 kHz stereo,
  ID3v2.3 + ID3v1 tags in ASCII, no cover art, and short ASCII names such as
  `Edith Piaf - La Vie en rose.mp3`, written at the root of the key.

The app has no authentication of its own: run it behind an authenticating
reverse proxy (for instance oauth2-proxy), never openly on the Internet.

## Running

```sh
docker run --rm -p 127.0.0.1:8080:8080 --read-only --tmpfs /tmp ghcr.io/rclsilver/usb-tunes:latest
```

Then open <http://localhost:8080> in Chrome.

| Variable      | Default          | Meaning                              |
|---------------|------------------|--------------------------------------|
| `LISTEN_ADDR` | `:8080`          | HTTP listen address                  |
| `WORK_DIR`    | `/tmp/usb-tunes` | Temporary files of each conversion   |
| `YTDLP`       | `yt-dlp`         | yt-dlp binary                        |
| `FFMPEG`      | `ffmpeg`         | ffmpeg binary                        |

`GET /healthz` answers `ok`.

## Development

```sh
CGO_ENABLED=0 go test ./...   # the MP3 test is skipped without ffmpeg
node --test web/*.test.mjs
docker build -t usb-tunes:dev .
```

The image is rebuilt every week so that yt-dlp keeps up with YouTube (tags
`latest` and `YYYYMMDD`). GitHub disables scheduled workflows after 60 days
without activity in the repository: re-enable it, or run the workflow by hand,
if downloads start failing.
