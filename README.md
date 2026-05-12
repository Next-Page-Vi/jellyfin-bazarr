# jellyfin-bazarr

[中文说明](README.zh-CN.md)

Repository: https://github.com/Next-Page-Vi/jellyfin-bazarr

Small Jellyfin to Sonarr/Radarr API adapter for Bazarr subtitle sync.

It exposes the subset of `/api/v3` endpoints Bazarr uses and maps Jellyfin
movies, series, episodes, file paths, media streams, and library roots into
Arr-shaped JSON.

## Docker Compose

Use this adapter in the same Docker Compose file as Bazarr. Copy
`docker-compose.example.yml`, then adjust the Jellyfin URL, API keys, user id,
and media volume.

```yaml
services:
  bazarr:
    image: lscr.io/linuxserver/bazarr:latest
    container_name: bazarr
    restart: unless-stopped
    ports:
      - "6767:6767"
    environment:
      PUID: "1000"
      PGID: "1000"
      TZ: "Etc/UTC"
    volumes:
      - ./bazarr/config:/config
      - /host/media:/media

  jellyfin-bazarr:
    image: ghcr.io/next-page-vi/jellyfin-bazarr:latest
    container_name: jellyfin-bazarr
    restart: unless-stopped
    environment:
      JB_API_KEY: "<bazarr-api-key>"
      JELLYFIN_URL: "http://jellyfin:8096"
      JELLYFIN_API_KEY: "<jellyfin-api-key>"
      JELLYFIN_USER_ID: "<optional-jellyfin-user-id>"
      JB_PATH_MAPPINGS: "/jellyfin/media=/media"
      JB_DEBUG: "0"
    volumes:
      - /host/media:/media:ro
```

## Publish

The GitHub Actions workflow builds Debian-based images and pushes them to GHCR
on pushes to `main` and version tags like `v0.1.0`.

```bash
git tag v0.1.0
git push origin main --tags
```

The published image name is:

```text
ghcr.io/next-page-vi/jellyfin-bazarr:latest
ghcr.io/next-page-vi/jellyfin-bazarr:v0.1.0
```

## Run From Source

```bash
export JB_API_KEY="<bazarr-api-key>"
export JELLYFIN_URL="http://jellyfin:8096"
export JELLYFIN_API_KEY="<jellyfin-api-key>"
export JELLYFIN_USER_ID="<optional-jellyfin-user-id>"
export JB_PATH_MAPPINGS="/jellyfin/media=/media"
export JB_DEBUG="1"
go run .
```

## Configuration

| Variable | Required | Default | Description |
| --- | --- | --- | --- |
| `JB_API_KEY` | yes | | API key Bazarr should use when connecting to this adapter. |
| `JELLYFIN_URL` | yes | | Jellyfin server URL. |
| `JELLYFIN_API_KEY` | yes | | Jellyfin API key. |
| `JELLYFIN_USER_ID` | no | first user | Jellyfin user id used for library item queries. |
| `JB_LISTEN` | no | `:8988` | HTTP listen address. |
| `JB_PATH_MAPPINGS` | no | | Semicolon-separated path mappings, for example `/jf/media=/media;/data=/media2`. |
| `JB_ROOT_FOLDERS` | no | Jellyfin libraries | Semicolon-separated root folders to return to Bazarr. |
| `JB_CACHE_TTL` | no | `2m` | Jellyfin response cache duration. |
| `JB_DEBUG` | no | `0` | Enable verbose API, Jellyfin, and path diagnostics. |

## Bazarr

Configure Bazarr Sonarr and/or Radarr with:

```text
Host: jellyfin-bazarr
Port: 8988
Base URL: /
API Key: <bazarr-api-key>
```

You can configure the same adapter as both Sonarr and Radarr if you want Bazarr
to sync Jellyfin series and movies.

## Existing subtitles

Bazarr detects existing external subtitles from its own filesystem, not from
Arr or Jellyfin subtitle metadata. The adapter only needs to return media paths
that Bazarr can access.

If Bazarr does not show existing subtitles:

1. Enable `JB_DEBUG=1` and check the logged `filePath`.
2. Open a shell inside the Bazarr container and verify the same path exists:

```bash
ls -l '/path/from/adapter/movie-or-episode.mkv'
ls -l '/path/from/adapter/movie-or-episode'.*.srt
```

3. If the path does not exist inside Bazarr, set `JB_PATH_MAPPINGS` so the
Jellyfin path is translated to the Bazarr-visible path, for example:

```bash
export JB_PATH_MAPPINGS="/jellyfin/media=/media"
```

`JB_PATH_MAPPINGS` must target Bazarr's mounted path, not the adapter
container's path. In debug mode the adapter logs Jellyfin's original path,
the mapped path, whether the adapter can stat it, and how many sibling subtitle
files it can see.

## Implemented endpoints

```text
GET /api/system/status
GET /api/v3/system/status
POST /api/v3/command
GET /api/v3/filesystem
GET /api/v3/tag
GET /api/v3/rootfolder
GET /api/v3/languageprofile
GET /api/v3/qualityprofile
GET /api/v3/qualityProfile
GET /api/v3/movie
GET /api/v3/movie/{id}
GET /api/v3/series
GET /api/v3/series/{id}
GET /api/v3/episode?seriesId={id}&includeEpisodeFile=true
GET /api/v3/episode/{id}
GET /api/v3/episodeFile?seriesId={id}
GET /api/v3/episodeFile/{id}
GET /api/v3/history
```

`history` and `command` are intentionally no-op compatibility endpoints. Bazarr
does not need real Arr history or queued commands for initial media sync.
