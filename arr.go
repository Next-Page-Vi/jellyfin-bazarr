package main

import (
	"context"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Adapter struct {
	cfg   Config
	jf    *JellyfinClient
	cache *Cache
}

func NewAdapter(cfg Config, jf *JellyfinClient) *Adapter {
	return &Adapter{cfg: cfg, jf: jf, cache: NewCache(cfg.CacheTTL)}
}

func (a *Adapter) Status(app string) map[string]any {
	if app == "" {
		app = "JellyfinBazarr"
	}
	return map[string]any{
		"appName":        app,
		"instanceName":   "jellyfin-bazarr",
		"version":        "3.0.0",
		"branch":         "main",
		"isProduction":   true,
		"isLinux":        true,
		"authentication": "none",
		"startTime":      time.Now().UTC().Format(time.RFC3339),
	}
}

func (a *Adapter) Tags() []map[string]any {
	return []map[string]any{}
}

func (a *Adapter) LanguageProfiles() []map[string]any {
	return []map[string]any{{
		"id":             1,
		"name":           "Default",
		"upgradeAllowed": true,
		"cutoff":         map[string]any{"id": 1, "name": "Any"},
		"languages": []map[string]any{{
			"id":       1,
			"language": map[string]any{"id": 1, "name": "Any"},
			"allowed":  true,
		}},
	}}
}

func (a *Adapter) QualityProfiles() []map[string]any {
	return []map[string]any{{
		"id":             1,
		"name":           "Default",
		"upgradeAllowed": true,
		"cutoff":         1,
		"language":       map[string]any{"id": 1, "name": "Any"},
		"items": []map[string]any{{
			"id":      1,
			"name":    "Any",
			"quality": map[string]any{"id": 1, "name": "Any", "source": "unknown", "resolution": 0},
			"allowed": true,
		}},
	}}
}

func (a *Adapter) RootFolders(ctx context.Context) ([]map[string]any, error) {
	roots := append([]string{}, a.cfg.RootFolders...)
	if len(roots) == 0 {
		libs, err := a.cache.Libraries(ctx, a.jf)
		if err == nil {
			for _, lib := range libs {
				if !lib.Enabled() || lib.CollectionType == "boxsets" {
					continue
				}
				for _, path := range lib.Paths() {
					mapped := cleanRoot(applyPathMappings(path, a.cfg.PathMappings))
					if mapped != "" {
						roots = append(roots, mapped)
					}
				}
			}
		}
	}
	roots = uniqueStrings(roots)
	if a.cfg.Debug {
		log.Printf("arr rootfolder count=%d roots=%v", len(roots), roots)
	}
	out := make([]map[string]any, 0, len(roots))
	for i, root := range roots {
		out = append(out, map[string]any{
			"id":              i + 1,
			"path":            root,
			"accessible":      true,
			"freeSpace":       0,
			"unmappedFolders": []any{},
		})
	}
	return out, nil
}

func (a *Adapter) Movies(ctx context.Context) ([]map[string]any, error) {
	items, err := a.cache.Movies(ctx, a.jf)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if item.Type != "" && item.Type != "Movie" {
			continue
		}
		out = append(out, a.movie(item))
	}
	a.logCollectionSample("movie", out)
	return out, nil
}

func (a *Adapter) Movie(ctx context.Context, id int) (map[string]any, bool, error) {
	items, err := a.cache.Movies(ctx, a.jf)
	if err != nil {
		return nil, false, err
	}
	for _, item := range items {
		if (item.Type == "" || item.Type == "Movie") && stableID("movie", item.ID) == id {
			return a.movie(item), true, nil
		}
	}
	return nil, false, nil
}

func (a *Adapter) Series(ctx context.Context) ([]map[string]any, error) {
	items, err := a.cache.Series(ctx, a.jf)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if item.Type != "" && item.Type != "Series" {
			continue
		}
		out = append(out, a.series(item))
	}
	a.logCollectionSample("series", out)
	return out, nil
}

func (a *Adapter) SeriesOne(ctx context.Context, id int) (map[string]any, bool, error) {
	items, err := a.cache.Series(ctx, a.jf)
	if err != nil {
		return nil, false, err
	}
	for _, item := range items {
		if (item.Type == "" || item.Type == "Series") && stableID("series", item.ID) == id {
			return a.series(item), true, nil
		}
	}
	return nil, false, nil
}

func (a *Adapter) Episodes(ctx context.Context, seriesID int) ([]map[string]any, error) {
	series, err := a.seriesByArrID(ctx, seriesID)
	if err != nil || series.ID == "" {
		return nil, err
	}
	items, err := a.cache.Episodes(ctx, a.jf, series.ID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, a.episode(seriesID, item))
	}
	a.logCollectionSample("episode", out)
	return out, nil
}

func (a *Adapter) Episode(ctx context.Context, id int) (map[string]any, bool, error) {
	seriesItems, err := a.cache.Series(ctx, a.jf)
	if err != nil {
		return nil, false, err
	}
	for _, series := range seriesItems {
		arrSeriesID := stableID("series", series.ID)
		episodes, err := a.cache.Episodes(ctx, a.jf, series.ID)
		if err != nil {
			return nil, false, err
		}
		for _, episode := range episodes {
			if stableID("episode", episode.ID) == id {
				return a.episode(arrSeriesID, episode), true, nil
			}
		}
	}
	return nil, false, nil
}

func (a *Adapter) EpisodeFiles(ctx context.Context, seriesID int) ([]map[string]any, error) {
	episodes, err := a.Episodes(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(episodes))
	for _, ep := range episodes {
		if file, ok := ep["episodeFile"].(map[string]any); ok {
			out = append(out, file)
		}
	}
	return out, nil
}

func (a *Adapter) EpisodeFile(ctx context.Context, id int) (map[string]any, bool, error) {
	ep, ok, err := a.Episode(ctx, id)
	if err != nil || !ok {
		return nil, ok, err
	}
	file, ok := ep["episodeFile"].(map[string]any)
	return file, ok, nil
}

func (a *Adapter) History() map[string]any {
	return map[string]any{
		"page":          1,
		"pageSize":      10,
		"sortKey":       "date",
		"sortDirection": "descending",
		"totalRecords":  0,
		"records":       []any{},
	}
}

func (a *Adapter) Command(name string) map[string]any {
	if name == "" {
		name = "Unknown"
	}
	return map[string]any{
		"id":          stableID("command", name),
		"name":        name,
		"commandName": name,
		"status":      "completed",
		"queued":      time.Now().UTC().Format(time.RFC3339),
		"started":     time.Now().UTC().Format(time.RFC3339),
		"ended":       time.Now().UTC().Format(time.RFC3339),
	}
}

func (a *Adapter) Filesystem(ctx context.Context, path string, includeFiles bool) ([]map[string]any, error) {
	if path == "" {
		roots, err := a.RootFolders(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(roots))
		for _, root := range roots {
			rootPath, _ := root["path"].(string)
			if rootPath == "" {
				continue
			}
			out = append(out, filesystemEntry(rootPath, true, 0, time.Time{}))
		}
		return out, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		if a.cfg.Debug {
			log.Printf("arr filesystem path=%q err=%v", path, err)
		}
		return []map[string]any{}, nil
	}
	out := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if !info.IsDir() && !includeFiles {
			continue
		}
		out = append(out, filesystemEntry(filepath.Join(path, entry.Name()), info.IsDir(), info.Size(), info.ModTime()))
	}
	sort.Slice(out, func(i, j int) bool {
		leftType, _ := out[i]["type"].(string)
		rightType, _ := out[j]["type"].(string)
		if leftType != rightType {
			return leftType == "folder"
		}
		leftName, _ := out[i]["name"].(string)
		rightName, _ := out[j]["name"].(string)
		return strings.ToLower(leftName) < strings.ToLower(rightName)
	})
	return out, nil
}

func filesystemEntry(path string, isDir bool, size int64, modified time.Time) map[string]any {
	entryType := "file"
	if isDir {
		entryType = "folder"
	}
	lastModified := ""
	if !modified.IsZero() {
		lastModified = modified.UTC().Format(time.RFC3339)
	}
	return map[string]any{
		"type":         entryType,
		"name":         filepath.Base(path),
		"path":         path,
		"size":         size,
		"extension":    strings.TrimPrefix(filepath.Ext(path), "."),
		"lastModified": lastModified,
	}
}

func (a *Adapter) JellyfinImageURL(path string) (string, bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for len(parts) > 0 && (parts[0] == "api" || parts[0] == "v3") {
		parts = parts[1:]
	}
	if len(parts) < 4 || parts[0] != "Items" || parts[2] != "Images" {
		return "", false
	}
	imageType := normalizeImageType(parts[3])
	if imageType == "" {
		return "", false
	}
	u := strings.TrimRight(a.cfg.JellyfinURL, "/") + "/Items/" + url.PathEscape(parts[1]) + "/Images/" + imageType
	q := url.Values{}
	q.Set("api_key", a.cfg.JellyfinAPIKey)
	return u + "?" + q.Encode(), true
}

func (a *Adapter) movie(item JFItem) map[string]any {
	arrID := stableID("movie", item.ID)
	path := a.mappedPath(item)
	file := a.fileObject("movieFile", arrID, item, item.MediaSources, item.MediaStreams)
	hasFile := file["path"] != ""
	return map[string]any{
		"id":                  arrID,
		"title":               item.Name,
		"originalTitle":       firstNonEmpty(item.OriginalTitle, item.Name),
		"sortTitle":           sortTitle(item.Name),
		"year":                item.ProductionYear,
		"tmdbId":              intProvider(item.ProviderIDs, "Tmdb"),
		"imdbId":              item.ProviderIDs["Imdb"],
		"overview":            item.Overview,
		"path":                dirname(path),
		"qualityProfileId":    1,
		"profileId":           1,
		"monitored":           true,
		"hasFile":             hasFile,
		"isAvailable":         hasFile,
		"minimumAvailability": "released",
		"runtime":             ticksToMinutes(item.RunTimeTicks),
		"images":              images(item.ID),
		"alternateTitles":     []any{},
		"tags":                []int{},
		"movieFile":           file,
	}
}

func (a *Adapter) series(item JFItem) map[string]any {
	arrID := stableID("series", item.ID)
	path := applyPathMappings(item.Path, a.cfg.PathMappings)
	return map[string]any{
		"id":                arrID,
		"title":             item.Name,
		"sortTitle":         sortTitle(item.Name),
		"status":            "continuing",
		"ended":             item.EndDate != "",
		"overview":          item.Overview,
		"images":            images(item.ID),
		"remotePoster":      "",
		"seasons":           []any{},
		"year":              item.ProductionYear,
		"path":              path,
		"qualityProfileId":  1,
		"languageProfileId": 1,
		"seasonFolder":      true,
		"monitored":         true,
		"runtime":           ticksToMinutes(item.RunTimeTicks),
		"tvdbId":            intProvider(item.ProviderIDs, "Tvdb"),
		"imdbId":            item.ProviderIDs["Imdb"],
		"tmdbId":            intProvider(item.ProviderIDs, "Tmdb"),
		"firstAired":        item.PremiereDate,
		"lastAired":         item.PremiereDate,
		"seriesType":        "standard",
		"cleanTitle":        sortTitle(item.Name),
		"titleSlug":         sortTitle(item.Name),
		"genres":            item.Genres,
		"tags":              []int{},
		"alternateTitles":   []any{},
		"statistics":        map[string]any{},
	}
}

func (a *Adapter) episode(seriesID int, item JFItem) map[string]any {
	file := a.fileObject("episodeFile", seriesID, item, item.MediaSources, item.MediaStreams)
	id := stableID("episode", item.ID)
	fileID := id
	file["id"] = fileID
	file["seriesId"] = seriesID
	return map[string]any{
		"id":                    id,
		"seriesId":              seriesID,
		"episodeFileId":         fileID,
		"seasonNumber":          item.ParentIndexNumber,
		"episodeNumber":         item.IndexNumber,
		"absoluteEpisodeNumber": nil,
		"title":                 item.Name,
		"overview":              item.Overview,
		"airDate":               dateOnly(item.PremiereDate),
		"airDateUtc":            item.PremiereDate,
		"monitored":             true,
		"hasFile":               file["path"] != "",
		"episodeFile":           file,
	}
}

func (a *Adapter) fileObject(kind string, parentID int, item JFItem, sources []JFMediaSource, streams []JFMediaStream) map[string]any {
	source := firstSource(sources)
	filePath := source.Path
	if filePath == "" {
		filePath = item.Path
	}
	mappedPath := applyPathMappings(filePath, a.cfg.PathMappings)
	if len(streams) == 0 {
		streams = source.MediaStreams
	}
	size := source.Size
	if size == 0 {
		size = fileSize(mappedPath)
	}
	if a.cfg.Debug {
		log.Printf("arr file kind=%s itemId=%s originalPath=%q mappedPath=%q exists=%t size=%d externalSubtitleCount=%d subtitleStreamCount=%d",
			kind, item.ID, filePath, mappedPath, pathExists(mappedPath), size, externalSubtitleCount(mappedPath), subtitleStreamCount(streams))
	}
	resolution := resolution(streams)
	qualityName := qualityName(resolution)
	mediaInfo := mediaInfo(streams)
	languages := languages(streams)
	id := stableID(kind, firstNonEmpty(source.ID, item.ID, mappedPath))
	out := map[string]any{
		"id":           id,
		"path":         mappedPath,
		"size":         size,
		"relativePath": filepath.Base(mappedPath),
		"quality": map[string]any{
			"quality": map[string]any{
				"id":         1,
				"name":       qualityName,
				"source":     "web",
				"resolution": resolution,
			},
			"revision": map[string]any{"version": 1, "real": 0, "isRepack": false},
		},
		"languages": languages,
		"mediaInfo": mediaInfo,
		"sceneName": nil,
	}
	if kind == "movieFile" {
		out["movieId"] = parentID
	}
	if kind == "episodeFile" {
		out["seriesId"] = parentID
	}
	return out
}

func (a *Adapter) seriesByArrID(ctx context.Context, id int) (JFItem, error) {
	items, err := a.cache.Series(ctx, a.jf)
	if err != nil {
		return JFItem{}, err
	}
	for _, item := range items {
		if stableID("series", item.ID) == id {
			return item, nil
		}
	}
	return JFItem{}, nil
}

func (a *Adapter) mappedPath(item JFItem) string {
	source := firstSource(item.MediaSources)
	if source.Path != "" {
		return applyPathMappings(source.Path, a.cfg.PathMappings)
	}
	return applyPathMappings(item.Path, a.cfg.PathMappings)
}

func (a *Adapter) logCollectionSample(kind string, values []map[string]any) {
	if !a.cfg.Debug {
		return
	}
	log.Printf("arr %s count=%d", kind, len(values))
	limit := len(values)
	if limit > 5 {
		limit = 5
	}
	for i := 0; i < limit; i++ {
		value := values[i]
		title, _ := value["title"].(string)
		path, _ := value["path"].(string)
		filePath := ""
		switch kind {
		case "movie":
			if file, ok := value["movieFile"].(map[string]any); ok {
				filePath, _ = file["path"].(string)
			}
		case "episode":
			if file, ok := value["episodeFile"].(map[string]any); ok {
				filePath, _ = file["path"].(string)
			}
		}
		if filePath != "" {
			log.Printf("arr %s sample index=%d title=%q path=%q filePath=%q fileExists=%t externalSubtitleCount=%d",
				kind, i, title, path, filePath, pathExists(filePath), externalSubtitleCount(filePath))
		} else {
			log.Printf("arr %s sample index=%d title=%q path=%q pathExists=%t",
				kind, i, title, path, pathExists(path))
		}
	}
}

func firstSource(sources []JFMediaSource) JFMediaSource {
	if len(sources) > 0 {
		return sources[0]
	}
	return JFMediaSource{}
}

func resolution(streams []JFMediaStream) int {
	for _, stream := range streams {
		if !strings.EqualFold(stream.Type, "Video") {
			continue
		}
		if stream.Height >= 2000 || stream.Width >= 3800 {
			return 2160
		}
		if stream.Height >= 1000 || stream.Width >= 1900 {
			return 1080
		}
		if stream.Height >= 700 || stream.Width >= 1200 {
			return 720
		}
		if stream.Height > 0 {
			return stream.Height
		}
	}
	return 0
}

func qualityName(res int) string {
	switch {
	case res >= 2160:
		return "WEBDL-2160p"
	case res >= 1080:
		return "WEBDL-1080p"
	case res >= 720:
		return "WEBDL-720p"
	case res > 0:
		return "WEBDL-" + strconv.Itoa(res) + "p"
	default:
		return "Unknown-0p"
	}
}

func mediaInfo(streams []JFMediaStream) map[string]any {
	info := map[string]any{}
	for _, stream := range streams {
		switch strings.ToLower(stream.Type) {
		case "video":
			if stream.Codec != "" {
				info["videoCodec"] = stream.Codec
			}
			if stream.Width > 0 {
				info["width"] = stream.Width
			}
			if stream.Height > 0 {
				info["height"] = stream.Height
			}
		case "audio":
			if _, ok := info["audioCodec"]; !ok && stream.Codec != "" {
				info["audioCodec"] = stream.Codec
			}
		}
	}
	return info
}

func languages(streams []JFMediaStream) []map[string]any {
	seen := map[string]bool{}
	var out []map[string]any
	for _, stream := range streams {
		if !strings.EqualFold(stream.Type, "Audio") {
			continue
		}
		name := languageName(stream.Language)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, map[string]any{"id": len(out) + 1, "name": name})
	}
	if len(out) == 0 {
		out = append(out, map[string]any{"id": 1, "name": "Unknown"})
	}
	return out
}

func subtitleStreamCount(streams []JFMediaStream) int {
	count := 0
	for _, stream := range streams {
		if strings.EqualFold(stream.Type, "Subtitle") {
			count++
		}
	}
	return count
}

func languageName(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	switch code {
	case "eng", "en":
		return "English"
	case "jpn", "ja", "jp":
		return "Japanese"
	case "chi", "zho", "zh", "chs", "cht":
		return "Chinese"
	case "":
		return ""
	default:
		return strings.ToUpper(code)
	}
}

func images(itemID string) []map[string]any {
	return []map[string]any{
		{"coverType": "poster", "url": "/Items/" + itemID + "/Images/Primary.jpg"},
		{"coverType": "fanart", "url": "/Items/" + itemID + "/Images/Backdrop.jpg"},
	}
}

var imageSuffixPattern = regexp.MustCompile(`-(\d+)$`)

func normalizeImageType(raw string) string {
	raw = strings.TrimSuffix(raw, ".jpg")
	raw = strings.TrimSuffix(raw, ".jpeg")
	raw = strings.TrimSuffix(raw, ".png")
	raw = imageSuffixPattern.ReplaceAllString(raw, "")
	switch strings.ToLower(raw) {
	case "primary", "poster":
		return "Primary"
	case "backdrop", "fanart":
		return "Backdrop"
	default:
		return ""
	}
}

func intProvider(ids map[string]string, key string) int {
	if ids == nil {
		return 0
	}
	value, _ := strconv.Atoi(ids[key])
	return value
}

func ticksToMinutes(ticks int64) int {
	if ticks <= 0 {
		return 0
	}
	return int(ticks / 10_000_000 / 60)
}

func sortTitle(title string) string {
	title = strings.ToLower(strings.TrimSpace(title))
	replacer := strings.NewReplacer(" ", "", ":", "", "'", "", "\"", "", ".", "", "-", "")
	return replacer.Replace(title)
}

func dateOnly(value string) string {
	if value == "" {
		return ""
	}
	if len(value) >= 10 {
		return value[:10]
	}
	return value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, value := range values {
		value = cleanRoot(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}
