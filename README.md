# eter

Terminal radio for YouTube streams, videos, playlists and internet radio. Playback runs in mpv, eter is only a front end for it, like ncmpcpp for mpd.

![eter](docs/screenshot.png)

## Requirements

mpv, yt-dlp and Deno (yt-dlp needs it for YouTube), plus Go 1.24+ to build.

```sh
sudo pacman -S mpv yt-dlp deno
```

From a clone, `./scripts/install.sh` builds eter and installs it to `~/.local/bin`. Or install directly with Go:

```sh
go install github.com/pr0sp3ro/eter/cmd/eter@latest
```

## Usage

Run `eter`, add a station with `a` (URL) or `s` (YouTube search) and press `enter`. mpv runs in the background, so `q` closes the UI and the music keeps playing, while `Q` stops mpv too. On the next start eter resumes the last station and volume. `?` lists all keys.

Stations are **live** (streams) or **vod** (videos and playlists), detected when added. Live stations start at the live edge, seek only within the buffer and `L` jumps back to live. When you add a stream, eter offers to save the channel's `/live` URL, which survives stream restarts.

Other keys: `/` filter, `t` tags, `f` favorite, `c` check all stations, `H` history.

## Files

| Path | Contents |
| --- | --- |
| `~/.config/eter/config.toml` | Optional settings and key overrides |
| `~/.local/share/eter/stations.toml` | Stations |
| `~/.local/state/eter/` | Last station, volume, history, mpv log |

```toml
ytdl_format = "bestaudio/best"  # audio only by default
back_buffer = "128MiB"          # how far back live stations can seek
seek_step = 10
volume_step = 5
mpv_args = []                   # applied when eter starts a new mpv

[keys]
rename = ["R"]
```

Media keys and `playerctl` work with [mpv-mpris](https://github.com/hoyon/mpv-mpris). To skip sponsor and talk segments in videos, load [mpv_sponsorblock_minimal](https://codeberg.org/jouni/mpv_sponsorblock_minimal) through `mpv_args`:

```toml
mpv_args = [
  "--script=~/.local/share/eter/sponsorblock_minimal.lua",
  "--script-opts-append=sponsorblock_minimal-categories=sponsor;music_offtopic",
]
```
