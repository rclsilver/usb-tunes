# usb-tunes — design

## Intent

A web page that elderly people can use on their own to:
1. search for a song or a video on YouTube;
2. put its soundtrack on a USB key plugged into **their** computer;
3. see what is on the key and remove what they no longer want.

The key is then played by a **car radio** and a **hi-fi system**. Success means
an elderly person manages it without help, and the song plays first time in
the car.

## Goals
- Three gestures at most: search, click "Put on the key", done.
- Files that old players read: MP3 only, short names without accents,
  readable ID3 tags.
- Key management: list of songs, removal with confirmation.

## Non-goals
- No video, no whole YouTube playlists, no server-side library (the server
  keeps nothing).
- No in-page audio playback (possible later, see "Left to the builder").
- No Firefox, Safari or mobile support.

## Anti-goals (failure even if it "works")
- An interface with menus, settings or jargon ("bitrate", "directory").
- Files the car radio ignores or shows as garbled characters.
- Removing something from the key without a clear confirmation.
- A YouTube converter reachable on the Internet without authentication.

## Constraints
- The key is plugged into the visitor's computer, not the server. Writing
  goes through the **File System Access API**
  (`showDirectoryPicker({mode: "readwrite"})`), only available in **desktop
  Chrome and Edge**. Other browsers get one simple message: "Open this page
  with Google Chrome" (in French).
- The browser asks for permission again in each new session. The folder
  handle is kept in IndexedDB: on return, a single "Allow access to my key"
  button, without picking it again.
- The API does not expose the key's free space: show the number of songs and
  their total size, not the remaining space. A write error (key full or
  unplugged) shows a clear message.
- yt-dlp breaks regularly when YouTube changes, and YouTube now needs a JS
  runtime (deno) plus the `yt-dlp-ejs` challenge solver. The image must be
  rebuilt often with an up-to-date yt-dlp.
- Deployed on Kubernetes behind an authenticating reverse proxy, with the
  image pinned by digest. The app itself trusts that proxy.

## Approaches considered
- **A — Web app + direct key access from the browser** ✅ *chosen.* Nothing to
  install for the users, one app to maintain; limited to Chrome/Edge.
- B — Locally installed app: detects the key by itself, any browser, but
  yt-dlp must be installed and updated on each elderly person's computer.
  Rejected.
- C — Plain download button: works everywhere, but users must drag the file
  onto the key themselves, which is exactly the blocking step. Rejected.

## Decided with the user
- Approach A.
- The key is played by a car radio and a hi-fi system.
- Access protected by the identity provider, with a long session.

## Design (builder's calls, approved with this document)

### One screen, very large
```
┌──────────────────────────────────────────────────────┐
│  🔌 Ma clé USB : prête ✔        [ Changer de clé ]   │
├──────────────────────────────────────────────────────┤
│  Quelle chanson voulez-vous ?                        │
│  [ Édith Piaf la vie en rose            ] [Chercher] │
│                                                      │
│  ┌─────┐ La Vie en rose — Édith Piaf     3 min 07    │
│  │ img │                 [ ➕ Mettre sur la clé ]     │
│  └─────┘                                             │
│  ┌─────┐ ...                                         │
├──────────────────────────────────────────────────────┤
│  Sur ma clé (12 chansons, 54 Mo)                     │
│   ♪ Edith Piaf - La vie en rose        [ 🗑 Retirer ] │
│   ♪ ...                                              │
└──────────────────────────────────────────────────────┘
```
- UI copy in French. Text at least 20 px, buttons at least 56 px high, high
  contrast, plain language, no settings.
- **First visit**: only one big "Choose my USB key" button, with two lines
  of explanation ("Plug in your key, then click here").
- **Progress**: the card shows "Preparing…", then "Copying to the key…",
  then "✔ On the key". No percentage.
- **Removal**: a confirmation dialog, "Remove “La vie en rose” from the key?
  [Yes, remove] [No]".
- Search: 8 results, each with a thumbnail, title and duration.

### Produced files (car-radio compatibility)
- MP3 CBR 192 kb/s, 44.1 kHz, stereo (some old car radios dislike VBR).
- ID3v2.3 (not 2.4) + ID3v1, ASCII-transliterated title/artist ("Edith
  Piaf"), no embedded cover (some players crash on it).
- File name `Artist - Title.mp3`, ASCII-transliterated, without
  `\/:*?"<>|`, 60 characters maximum, with ` (2)` appended on duplicates.
- Files are written at the root of the chosen key, with no subfolder.
- The "On my key" list shows only root-level `.mp3` files and never touches
  other files.

### Architecture
- **Go backend** (single binary) serving the static page and two endpoints:
  - `GET /api/search?q=` → `yt-dlp "ytsearch8:<q>" --flat-playlist -J` →
    title, channel, duration, thumbnail, id;
  - `POST /api/audio {id}` → yt-dlp + ffmpeg in a temporary directory, then
    the MP3 is streamed back with the proposed file name. The temporary file
    is removed once sent.
  - Only valid video ids are accepted (regex), duration is capped at 20 min,
    and at most two conversions run at once.
- **Frontend**: HTML/CSS/JS without a framework or build step. It fetches the
  MP3 as a `Blob` and writes it to the key through the handle
  (`getFileHandle(name, {create:true})` → `createWritable()`).
- **Image**: Go + yt-dlp + deno + ffmpeg, published on GHCR, rebuilt weekly by
  CI with the latest yt-dlp.
- **Auth**: oauth2-proxy sidecar in front of an OpenID Connect identity
  provider (long cookie, about 90 days). The app itself has no notion of
  users.

## Risks
1. Does Chrome allow picking the **root** of a USB key (`E:\`) with
   `showDirectoryPicker`? It blocks some system folders. Fallback: ask to
   create and choose a "Musique" folder on the key. To be checked with a real
   key at acceptance.
2. Downloading from a residential IP without cookies or a PO token: checked on
   2026-12-26, it works once `yt-dlp-ejs` and deno are installed (without
   them, HTTP 403).

## Left to the builder
- Exact message wording, colours and typography (in a "very readable" spirit).
- Previewing a song before adding it: later, out of V1.
