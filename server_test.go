package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestBazarrEndpoints(t *testing.T) {
	cfg := Config{
		APIKey:         "secret",
		JellyfinURL:    "http://jellyfin.local",
		JellyfinAPIKey: "jf-secret",
		JellyfinUserID: "user1",
		PathMappings:   []PathMapping{{From: "/jfmedia", To: "/media"}},
		CacheTTL:       time.Minute,
	}
	jf := NewJellyfinClient(cfg)
	jf.http = &http.Client{Transport: fakeTransport{t: t}}
	srv := NewServer(cfg, NewAdapter(cfg, jf))

	movies := getJSON[[]map[string]any](t, srv, "/api/v3/movie?apikey=secret")
	if len(movies) != 1 {
		t.Fatalf("expected one movie, got %d", len(movies))
	}
	movie := movies[0]
	if movie["hasFile"] != true {
		t.Fatalf("movie should have file: %#v", movie)
	}
	movieFile := movie["movieFile"].(map[string]any)
	if got := movieFile["path"]; got != "/media/movies/Movie (2024)/Movie.mkv" {
		t.Fatalf("mapped movie path mismatch: %v", got)
	}
	if got := movieFile["size"]; got != float64(123456789) {
		t.Fatalf("movie size mismatch: %v", got)
	}

	series := getJSON[[]map[string]any](t, srv, "/api/v3/series?apikey=secret")
	if len(series) != 1 {
		t.Fatalf("expected one series, got %d", len(series))
	}
	seriesID := int(series[0]["id"].(float64))
	if got := series[0]["path"]; got != "/media/tv/Show" {
		t.Fatalf("mapped series path mismatch: %v", got)
	}

	episodes := getJSON[[]map[string]any](t, srv, "/api/v3/episode?seriesId="+itoa(seriesID)+"&includeEpisodeFile=true&apikey=secret")
	if len(episodes) != 1 {
		t.Fatalf("expected one episode, got %d", len(episodes))
	}
	episode := episodes[0]
	if episode["hasFile"] != true {
		t.Fatalf("episode should have file: %#v", episode)
	}
	episodeFile := episode["episodeFile"].(map[string]any)
	if got := episodeFile["path"]; got != "/media/tv/Show/Season 01/S01E01.mkv" {
		t.Fatalf("mapped episode path mismatch: %v", got)
	}
	quality := episodeFile["quality"].(map[string]any)["quality"].(map[string]any)
	if got := quality["name"]; got != "WEBDL-1080p" {
		t.Fatalf("quality mismatch: %v", got)
	}

	files := getJSON[[]map[string]any](t, srv, "/api/v3/episodeFile?seriesId="+itoa(seriesID)+"&apikey=secret")
	if len(files) != 1 {
		t.Fatalf("expected one episode file, got %d", len(files))
	}

	roots := getJSON[[]map[string]any](t, srv, "/api/v3/rootfolder?apikey=secret")
	if len(roots) != 1 || roots[0]["path"] != "/media" {
		t.Fatalf("root folders mismatch: %#v", roots)
	}
}

func TestItemPathPreferredOverMediaSourcePath(t *testing.T) {
	cfg := Config{
		APIKey:         "secret",
		JellyfinURL:    "http://jellyfin.local",
		JellyfinAPIKey: "jf-secret",
		PathMappings:   []PathMapping{{From: "/library", To: "/media"}},
		CacheTTL:       time.Minute,
	}
	adapter := NewAdapter(cfg, NewJellyfinClient(cfg))

	episode := adapter.episode(1, JFItem{
		ID:   "episode-a",
		Name: "Pilot",
		Path: "/library/Show/Season 01/S01E01.mkv",
		MediaSources: []JFMediaSource{{
			ID:   "source-a",
			Path: "/downloads/releases/raw-file-name.mkv",
			Size: 123456789,
		}},
	})
	file := episode["episodeFile"].(map[string]any)
	if got := file["path"]; got != "/media/Show/Season 01/S01E01.mkv" {
		t.Fatalf("expected item path, got %v", got)
	}
	if got := file["relativePath"]; got != "S01E01.mkv" {
		t.Fatalf("expected item filename, got %v", got)
	}
}

func TestMissingItemPathDoesNotFallbackToMediaSourcePath(t *testing.T) {
	cfg := Config{APIKey: "secret", JellyfinURL: "http://jellyfin.local", JellyfinAPIKey: "jf-secret", CacheTTL: time.Minute}
	adapter := NewAdapter(cfg, NewJellyfinClient(cfg))

	episode := adapter.episode(1, JFItem{
		ID:   "episode-a",
		Name: "Pilot",
		MediaSources: []JFMediaSource{{
			ID:   "source-a",
			Path: "/downloads/releases/raw-file-name.mkv",
			Size: 123456789,
		}},
	})
	file := episode["episodeFile"].(map[string]any)
	if got := file["path"]; got != "" {
		t.Fatalf("expected empty path without item path, got %v", got)
	}
	if got := episode["hasFile"]; got != false {
		t.Fatalf("expected hasFile=false without item path, got %v", got)
	}
}

func TestBazarrOptionalEndpoints(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "shows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "movie.mkv"), []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		APIKey:         "secret",
		JellyfinURL:    "http://jellyfin.local",
		JellyfinAPIKey: "jf-secret",
		JellyfinUserID: "user1",
		RootFolders:    []string{root},
		CacheTTL:       time.Minute,
	}
	jf := NewJellyfinClient(cfg)
	srv := NewServer(cfg, NewAdapter(cfg, jf))

	roots := getJSON[[]map[string]any](t, srv, "/api/v3/filesystem?apikey=secret")
	if len(roots) != 1 || roots[0]["path"] != root || roots[0]["type"] != "folder" {
		t.Fatalf("filesystem roots mismatch: %#v", roots)
	}

	dirs := getJSON[[]map[string]any](t, srv, "/api/v3/filesystem?path="+url.QueryEscape(root)+"&apikey=secret")
	if len(dirs) != 1 || dirs[0]["name"] != "shows" {
		t.Fatalf("filesystem dirs mismatch: %#v", dirs)
	}

	all := getJSON[[]map[string]any](t, srv, "/api/v3/filesystem?path="+url.QueryEscape(root)+"&includeFiles=true&apikey=secret")
	if len(all) != 2 {
		t.Fatalf("filesystem includeFiles mismatch: %#v", all)
	}

	command := postJSON[map[string]any](t, srv, "/api/v3/command?apikey=secret", `{"name":"RescanMovie","movieId":1}`)
	if command["name"] != "RescanMovie" || command["status"] != "completed" {
		t.Fatalf("command mismatch: %#v", command)
	}
}

func TestAuth(t *testing.T) {
	cfg := Config{APIKey: "secret", JellyfinURL: "http://jellyfin.local", JellyfinAPIKey: "jf-secret", JellyfinUserID: "user1", CacheTTL: time.Minute}
	jf := NewJellyfinClient(cfg)
	jf.http = &http.Client{Transport: fakeTransport{t: t}}
	srv := NewServer(cfg, NewAdapter(cfg, jf))

	req := httptest.NewRequest(http.MethodGet, "/api/v3/movie", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestMisconfiguredBaseURLCompatibility(t *testing.T) {
	cfg := Config{APIKey: "secret", JellyfinURL: "http://jellyfin.local", JellyfinAPIKey: "jf-secret", JellyfinUserID: "user1", CacheTTL: time.Minute}
	jf := NewJellyfinClient(cfg)
	jf.http = &http.Client{Transport: fakeTransport{t: t}}
	srv := NewServer(cfg, NewAdapter(cfg, jf))

	status := getJSON[map[string]any](t, srv, "/api/v3/api/system/status?apikey=secret")
	if status["version"] != "3.0.0" {
		t.Fatalf("unexpected status: %#v", status)
	}
	movies := getJSON[[]map[string]any](t, srv, "/api/v3/api/v3/movie?apikey=secret")
	if len(movies) != 1 {
		t.Fatalf("expected one movie from normalized path, got %d", len(movies))
	}
}

type fakeTransport struct {
	t *testing.T
}

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Helper()
	var body string
	switch {
	case r.URL.Path == "/Users/user1/Items" && r.URL.Query().Get("IncludeItemTypes") == "Movie":
		body = `{"Items":[` + movieJSON() + `]}`
	case r.URL.Path == "/Users/user1/Items" && r.URL.Query().Get("IncludeItemTypes") == "Series":
		body = `{"Items":[` + seriesJSON() + `]}`
	case r.URL.Path == "/Shows/series-a/Episodes":
		body = `{"Items":[` + episodeJSON() + `]}`
	case r.URL.Path == "/Library/VirtualFolders":
		body = `[{"ItemId":"lib1","Name":"Media","LibraryOptions":{"PathInfos":[{"Path":"/jfmedia"}]}}]`
	default:
		f.t.Fatalf("unexpected Jellyfin request: %s?%s", r.URL.Path, r.URL.RawQuery)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewBufferString(body)),
		Request:    r,
	}, nil
}

func movieJSON() string {
	return `{
		"Id":"movie-a",
		"Name":"Movie",
		"OriginalTitle":"Movie",
		"Type":"Movie",
		"Path":"/jfmedia/movies/Movie (2024)/Movie.mkv",
		"Overview":"Movie overview",
		"ProductionYear":2024,
		"ProviderIds":{"Tmdb":"100","Imdb":"tt100"},
		"RunTimeTicks":72000000000,
		"MediaSources":[{
			"Id":"movie-source",
			"Path":"/jfmedia/movies/Movie (2024)/Movie.mkv",
			"Size":123456789,
			"MediaStreams":[
				{"Type":"Video","Codec":"h264","Width":1920,"Height":1080},
				{"Type":"Audio","Codec":"aac","Language":"eng"}
			]
		}]
	}`
}

func seriesJSON() string {
	return `{
		"Id":"series-a",
		"Name":"Show",
		"OriginalTitle":"Show",
		"Type":"Series",
		"Path":"/jfmedia/tv/Show",
		"Overview":"Show overview",
		"ProductionYear":2024,
		"ProviderIds":{"Tmdb":"200","Tvdb":"300","Imdb":"tt200"},
		"PremiereDate":"2024-01-01T00:00:00.0000000Z"
	}`
}

func episodeJSON() string {
	return `{
		"Id":"episode-a",
		"Name":"Pilot",
		"Type":"Episode",
		"SeriesId":"series-a",
		"SeriesName":"Show",
		"Path":"/jfmedia/tv/Show/Season 01/S01E01.mkv",
		"Overview":"Episode overview",
		"ParentIndexNumber":1,
		"IndexNumber":1,
		"PremiereDate":"2024-01-01T00:00:00.0000000Z",
		"MediaSources":[{
			"Id":"episode-source",
			"Path":"/jfmedia/tv/Show/Season 01/S01E01.mkv",
			"Size":987654321,
			"MediaStreams":[
				{"Type":"Video","Codec":"hevc","Width":1920,"Height":1080},
				{"Type":"Audio","Codec":"aac","Language":"jpn"}
			]
		}]
	}`
}

func getJSON[T any](t *testing.T, srv http.Handler, target string) T {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, u.String(), nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s returned %d", target, res.StatusCode)
	}
	var out T
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func postJSON[T any](t *testing.T, srv http.Handler, target string, body string) T {
	t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, u.String(), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST %s returned %d", target, res.StatusCode)
	}
	var out T
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func itoa(v int) string {
	return strconv.Itoa(v)
}
