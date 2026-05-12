# jellyfin-bazarr

[English README](README.md)

仓库地址：https://github.com/Next-Page-Vi/jellyfin-bazarr

`jellyfin-bazarr` 是一个 Jellyfin 到 Sonarr/Radarr API 的轻量兼容层，用于让 Bazarr 从 Jellyfin 同步电影、剧集、剧集分集、媒体路径、媒体流信息和媒体库根目录。

它不是 Sonarr/Radarr 的完整替代品，只实现 Bazarr 实际使用的一组 `/api/v3` 接口。

## Docker Compose

建议把本适配层和 Bazarr 写在同一个 Docker Compose 文件中。复制 `docker-compose.example.yml`，然后按你的环境修改 Jellyfin 地址、API Key、用户 ID 和媒体目录挂载。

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

## 发布镜像

GitHub Actions 会使用 Debian 构建镜像，并在推送到 `main` 分支或推送 `v0.1.0` 这类版本标签时发布到 GHCR。

```bash
git tag v0.1.0
git push origin main --tags
```

发布后的镜像名：

```text
ghcr.io/next-page-vi/jellyfin-bazarr:latest
ghcr.io/next-page-vi/jellyfin-bazarr:v0.1.0
```

## 源码运行

```bash
export JB_API_KEY="<bazarr-api-key>"
export JELLYFIN_URL="http://jellyfin:8096"
export JELLYFIN_API_KEY="<jellyfin-api-key>"
export JELLYFIN_USER_ID="<optional-jellyfin-user-id>"
export JB_PATH_MAPPINGS="/jellyfin/media=/media"
export JB_DEBUG="1"
go run .
```

## 环境变量

| 变量 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `JB_API_KEY` | 是 | | Bazarr 连接本适配层时使用的 API Key。 |
| `JELLYFIN_URL` | 是 | | Jellyfin 服务地址。 |
| `JELLYFIN_API_KEY` | 是 | | Jellyfin API Key。 |
| `JELLYFIN_USER_ID` | 否 | 第一个用户 | 用于查询媒体库条目的 Jellyfin 用户 ID。 |
| `JB_LISTEN` | 否 | `:8988` | HTTP 监听地址。 |
| `JB_PATH_MAPPINGS` | 否 | | 路径映射，多个映射用分号分隔，例如 `/jf/media=/media;/data=/media2`。 |
| `JB_ROOT_FOLDERS` | 否 | Jellyfin 媒体库 | 返回给 Bazarr 的根目录，多个目录用分号分隔。 |
| `JB_CACHE_TTL` | 否 | `2m` | Jellyfin 响应缓存时间。 |
| `JB_DEBUG` | 否 | `0` | 开启 API、Jellyfin 请求和路径诊断日志。 |

## Bazarr 配置

在 Bazarr 的 Sonarr 和/或 Radarr 设置中填写：

```text
Host: jellyfin-bazarr
Port: 8988
Base URL: /
API Key: <bazarr-api-key>
```

如果希望 Bazarr 同时同步 Jellyfin 剧集和电影，可以把同一个适配层分别配置为 Sonarr 和 Radarr。

## 已有字幕识别

Bazarr 识别已有外挂字幕时，使用的是 Bazarr 自己容器内的文件系统，而不是 Jellyfin 的字幕元数据，也不是 Arr API 返回的字幕字段。

本适配层需要做的是把 `movieFile.path` 和 `episodeFile.path` 返回成 Bazarr 容器内能访问的路径。

如果 Bazarr 看不到已有字幕：

1. 开启 `JB_DEBUG=1`，查看日志里的 `filePath`。
2. 进入 Bazarr 容器，确认同一个路径是否存在：

```bash
ls -l '/path/from/adapter/movie-or-episode.mkv'
ls -l '/path/from/adapter/movie-or-episode'.*.srt
```

3. 如果路径不存在，设置 `JB_PATH_MAPPINGS`，把 Jellyfin 路径映射成 Bazarr 可见路径：

```bash
export JB_PATH_MAPPINGS="/jellyfin/media=/media"
```

注意：`JB_PATH_MAPPINGS` 的目标路径应该是 Bazarr 容器看到的路径，不是适配层容器看到的路径。开启 debug 后，日志会打印 Jellyfin 原始路径、映射后路径、适配层能否 `stat` 到文件，以及同目录能看到多少外挂字幕文件。

## 已实现接口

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

`history` 和 `command` 是兼容性空实现。Bazarr 初次媒体同步不需要真实的 Arr 历史记录或任务队列。
