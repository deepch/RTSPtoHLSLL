**English** · [Русский](README.ru.md) · [简体中文](README.zh-CN.md) · [Español](README.es.md) · [Português (Brasil)](README.pt-BR.md) · [Deutsch](README.de.md) · [Français](README.fr.md)

# RTSPtoHLSLL

[![Go 1.26.0](https://img.shields.io/badge/Go-1.26.0-007d9c)](go.mod) [![MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[Guide](doc/guide.md) · [API](doc/api.md) · [Configuration](config.json) · [Compose](doc/compose.yaml) · [Downloads v1.0.0](https://github.com/deepch/RTSPtoHLSLL/releases/tag/v1.0.0) (`./rtsptohlsll -version`)

**Media path** · RTSP → LL-HLS · H.264 / H.265 · AAC / Opus

Play partial segments to reduce latency. Use HTTPS for HTTP/2.

Serve RTSP cameras as Low-Latency HLS: about one second behind the
camera in browsers and on iPhones, plain HLS for every other player. The
server repackages the camera's H.264/H.265 and AAC into fragmented MP4
parts and segments without decoding them. One small Go binary, no ffmpeg,
HTTPS with Let's Encrypt built in.

> Sub-second latency: [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC)
> or [RTSPtoWSMP4f](https://github.com/deepch/RTSPtoWSMP4f). Classic HLS
> with longer segments for CDNs: [RTSPtoHLS](https://github.com/deepch/RTSPtoHLS).

<p align="center">
  <img src="doc/img/desktop-player.jpg" alt="Player in a desktop browser" width="74%">
  &nbsp;
  <img src="doc/img/mobile-player.jpg" alt="Player on a phone" width="22%">
</p>

- **Low-Latency HLS.** 0.2 s parts, blocking playlist reloads and preload
  hints: hls.js, Safari, iPhones, AVPlayer and ExoPlayer play about 1 s
  behind the camera. Other players (VLC, ffmpeg, TVs) play the same
  playlist as ordinary HLS.
- **H.264, H.265, AAC, Opus** in fMP4 (CMAF) segments that start at key
  frames. G.711 audio is dropped and the video still plays.
- **HTTPS and HTTP/2** with a Let's Encrypt certificate (`http_server_name`)
  or your own; HTTP keeps working next to it.
- **On demand.** A camera is packaged only while someone fetches its
  playlist, and on-demand cameras are disconnected 20 s later.
- **Built-in player.** Camera list, play by URL, grid, embed mode, sound,
  snapshot, PiP; CORS for players on other sites.

| Guide | Architecture | API |
|---|---|---|
| [install, recipes, players, embedding, troubleshooting](doc/guide.md) | [diagrams of the data flow and lifecycle](doc/architecture.md) | [playlist and segment URLs, errors, examples](doc/api.md) |

## Quick start

Download the archive for your system from
[Releases](https://github.com/deepch/RTSPtoHLSLL/releases/latest), unpack it, put your camera URL into
`config.json` and start it:

```bash
tar -xzf rtsptohlsll_v1.0.0_linux_amd64.tar.gz
cd rtsptohlsll_v1.0.0_linux_amd64
./rtsptohlsll
```

Open <http://127.0.0.1:8083>, or play `http://127.0.0.1:8083/stream/hls/{name}/index.m3u8` in any HLS player.

There are builds for Linux (x86, ARM, MIPS, RISC-V and more), Windows, macOS, FreeBSD,
OpenBSD and NetBSD ([which archive](doc/guide.md#download)).
Each binary is self-contained: the web UI is embedded, nothing else is
needed. `./rtsptohlsll -version` prints the version.

Docker, for `linux/amd64`, `linux/arm64` and `linux/arm/v7`:

```bash
docker run -p 8083:8083 -v $PWD/config.json:/app/config.json ghcr.io/deepch/rtsptohlsll
```

With `https_port` set, publish that port too (`-p 443:443`) and keep the
certificates in a volume (`-v certs:/app/certs`).

From source, with Go 1.26 or newer:

```bash
git clone https://github.com/deepch/RTSPtoHLSLL
cd RTSPtoHLSLL
make build        # or: go run .
./rtsptohlsll -config /etc/rtsptohlsll.json
```

## How it works

```mermaid
flowchart LR
    cam["camera"] -- "RTSP" --> hub["relay.Hub<br/>one session per camera"]
    hub --> mux["hls.Muxer<br/>fMP4 segments"]
    mux -- "index.m3u8" --> p1["browser / TV / VLC"]
    mux -- "seg/N.m4s" --> p2["browser / TV / VLC"]
```

1. A player asks for `index.m3u8`. The first request starts packaging the
   stream (and connects an on-demand camera); it is answered once the
   first segment exists.
2. Every packet goes into a [vdk `format/hls`](https://github.com/deepch/vdk)
   muxer. A segment ends at the first key frame after `segment_duration`,
   so each one starts with a key frame and plays on its own.
3. Inside a segment, a part is published every `part_duration`. Players
   ask for the next part before it exists (`_HLS_msn`/`_HLS_part`, preload
   hint) and the server answers as soon as it is written.
4. When nobody has requested anything for 30 s the packaging stops.

| Package | Job |
|---|---|
| `internal/config` | `config.json`: parse, defaults, validation |
| `internal/server` | pages, playlists and segments, one HLS session per watched stream |
| vdk `av/relay` | RTSP sessions, reconnects, fan-out |
| vdk `format/hls` | segmenting, playlists, LL-HLS parts and blocking reloads |

## Configuration

```json
{
  "server": {
    "http_port": ":8083",
    "cross_origin_domains": [],
    "segment_duration": 1,
    "segments": 6,
    "part_duration": 0.2,
    "https_port": "",
    "http_server_name": "",
    "tls_cert_file": "",
    "tls_key_file": ""
  },
  "streams": {
    "garage": {
      "url": "rtsp://127.0.0.1:554/Streaming/Channels/101",
      "on_demand": true,
      "disable_audio": false,
      "udp": false,
      "insecure_tls": false,
      "debug": false
    }
  }
}
```

| Key | Meaning |
|---|---|
| `http_port` | listen address, `:8083` or `127.0.0.1:8083` |
| `cross_origin_domains` | origins allowed to load the playlists from other sites (CORS). Empty: any origin |
| `segment_duration` | minimum segment length in seconds, 0.5–30, default 1. A segment ends at the first key frame after it, so the camera's key frame interval matters too |
| `segments` | segments in the playlist, 2–100, default 6 |
| `part_duration` | LL-HLS part length in seconds, 0.1 to half the segment, default 0.2 |
| `https_port` | HTTPS listen address, e.g. `:443`. Empty: HTTP only |
| `http_server_name` | domain name(s), comma-separated, to get a Let's Encrypt certificate for. Browse by this name, not by IP |
| `cert_cache` | directory for Let's Encrypt certificates, default `certs` |
| `tls_cert_file`, `tls_key_file` | your own PEM certificate and key instead of Let's Encrypt |
| `url` | `rtsp://` or `rtsps://` URL. Percent-encode special characters in the password (`@` → `%40`). Vendor URLs: [guide](doc/guide.md#camera-urls) |
| `on_demand` | connect to the camera only while somebody watches |
| `disable_audio` | do not set up the audio track |
| `udp` | ask the camera for RTP over UDP instead of TCP |
| `insecure_tls` | `rtsps://`: accept the camera's self-signed certificate |
| `debug` | log the RTSP dialogue |

Unknown keys are reported at start-up. Without a config file the server
starts with no cameras (play by URL only); `-listen :8083` sets the
address, `-config path` selects the file.

## Endpoints

| Request | Answer |
|---|---|
| `GET /stream/hls/{name}/index.m3u8` | the playlist; `init.mp4`, `seg/N.m4s` and `part/N.M.m4s` next to it |
| `GET /play/hls/{name}/index.m3u8` | the same, at the address of earlier versions |
| `GET /streams` | the streams and their playlist URLs as JSON |
| `GET /stream/url?url=rtsp://...` | `{"playlist": "/stream/hls/url-.../index.m3u8"}` for any RTSP URL |
| `GET /stream/player/{name}` | player page; `?embed=1` is the bare player for an `<iframe>` |
| `GET /grid` | every camera on one page; `?streams=a,b` picks some |

Details and examples: [doc/api.md](doc/api.md). `/stream/url` connects to
whatever URL the client sends; do not expose it to untrusted networks.

## Limitations

- **Latency.** About 1 s in players with LL-HLS support; players without
  it (VLC, most TVs) stay 2–3 segments behind. For less than a second use
  RTSPtoWebRTC.
- **Key frames.** Segments start at key frames: set the camera's I-frame
  interval to 1–2 s. Parts do not need key frames.
- **Codecs.** Video: H.264, H.265. Audio: AAC, Opus. G.711 is dropped;
  MJPEG is not supported. H.265 plays in Safari, and in Chrome/Edge with a
  hardware decoder.
- **Segments are fMP4**, not MPEG-TS (HLS version 7). Every current
  player supports them; very old set-top boxes may not.
- **No recording, no DVR window** beyond the segments in the playlist.

## Development

```bash
make check        # gofmt, go vet, tests with the race detector
make dist         # release archives for every platform in dist/
make help         # all targets
```

The tests run the server against a fake camera, fetch playlists and
segments over HTTP and check the media with `ffprobe` when it is
installed.

Publish a GitHub release for a version tag such as `v1.2.3`. The
Release workflow tests, builds the archives for every platform, attaches
them with `SHA256SUMS` to a GitHub release and pushes the Docker image
to `ghcr.io/deepch/rtsptohlsll` (tags `1.2.3`, `1.2`, `1`, `latest`).

## License

MIT. The player uses [hls.js](https://github.com/video-dev/hls.js)
(Apache 2.0, [license](web/static/js/hls.js-LICENSE.txt)).
Authors: [deepch](https://github.com/deepch) (streaming),
[vdalex25](https://github.com/vdalex25) (web).

## Local setup · Go 1.26.0+

Use a test source you control. Keep credentials outside the checkout. Run one server at a time. Replace the example address with your own source before sharing this service.

```sh
git clone https://github.com/deepch/RTSPtoHLSLL.git
cd RTSPtoHLSLL
go run . -config config.json
```

### Local sample · [config.json](config.json)

```json
{
  "server": {
    "http_port": ":8083"
  },
  "streams": {
    "H264_AAC": {
      "on_demand": false,
      "url": "rtsp://127.0.0.1:8554/demo"
    }
  }
}
```

Start [MediaMTX](https://github.com/bluenviron/mediamtx) on the same host, then run this synthetic publisher in a separate terminal. Stop it with Ctrl+C.

```sh
ffmpeg -re -f lavfi -i testsrc2=size=640x360:rate=25 -c:v libx264 -bf 0 -g 25 -f rtsp -rtsp_transport tcp rtsp://127.0.0.1:8554/demo
```

Open the page below. Check the first keyframe, codec support and firewall rules if the player stays blank.

<http://127.0.0.1:8083/stream/player/H264_AAC> · [API](doc/api.md) `GET /stream/hls/H264_AAC/index.m3u8`

> The dynamic URL limit (1024 entries, 24 hours idle, HTTP 503 at capacity) applies to the branch after v1.0.0.

### Docker Compose · Linux

Build the image locally. The Compose example uses host networking on Linux. Use a private network.

```sh
docker compose -f doc/compose.yaml up --build
```

In a container, loopback points to the container. For a source on the host, use a reachable address in a private copy of the configuration.

### Verify the checkout

```sh
go test -short ./...
python3 .github/check_docs.py
```

Related projects · [RTSPtoWeb](https://github.com/deepch/RTSPtoWeb) · [RTSPtoWebRTC](https://github.com/deepch/RTSPtoWebRTC) · [vdk](https://github.com/deepch/vdk) · [MIT](LICENSE)
