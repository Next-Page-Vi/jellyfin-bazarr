package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Server struct {
	cfg     Config
	adapter *Adapter
	mux     *http.ServeMux
}

func NewServer(cfg Config, adapter *Adapter) *Server {
	s := &Server{cfg: cfg, adapter: adapter, mux: http.NewServeMux()}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	originalPath := r.URL.Path
	if rewritten := normalizeBasePath(r.URL.Path); rewritten != r.URL.Path {
		clone := r.Clone(r.Context())
		clone.URL.Path = rewritten
		r = clone
	}
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	s.mux.ServeHTTP(rec, r)
	if originalPath != r.URL.Path {
		log.Printf("api request method=%s path=%s normalized=%s query=%s status=%d duration=%s remote=%s",
			r.Method, originalPath, r.URL.Path, redactQuery(r.URL.RawQuery), rec.status, time.Since(start), r.RemoteAddr)
	} else {
		log.Printf("api request method=%s path=%s query=%s status=%d duration=%s remote=%s",
			r.Method, r.URL.Path, redactQuery(r.URL.RawQuery), rec.status, time.Since(start), r.RemoteAddr)
	}
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/system/status", s.handleStatus)
	s.mux.HandleFunc("/api/v3/system/status", s.handleStatus)
	s.mux.HandleFunc("/api/v3/command", s.auth(s.handleCommand))
	s.mux.HandleFunc("/api/v3/filesystem", s.auth(s.handleFilesystem))
	s.mux.HandleFunc("/api/v3/tag", s.auth(s.handleTags))
	s.mux.HandleFunc("/api/v3/rootfolder", s.auth(s.handleRootFolders))
	s.mux.HandleFunc("/api/v3/languageprofile", s.auth(s.handleLanguageProfiles))
	s.mux.HandleFunc("/api/v3/qualityprofile", s.auth(s.handleQualityProfiles))
	s.mux.HandleFunc("/api/v3/qualityProfile", s.auth(s.handleQualityProfiles))
	s.mux.HandleFunc("/api/v3/movie", s.auth(s.handleMovies))
	s.mux.HandleFunc("/api/v3/movie/", s.auth(s.handleMovie))
	s.mux.HandleFunc("/api/v3/series", s.auth(s.handleSeries))
	s.mux.HandleFunc("/api/v3/series/", s.auth(s.handleSeriesOne))
	s.mux.HandleFunc("/api/v3/episode", s.auth(s.handleEpisodes))
	s.mux.HandleFunc("/api/v3/episode/", s.auth(s.handleEpisode))
	s.mux.HandleFunc("/api/v3/episodeFile", s.auth(s.handleEpisodeFiles))
	s.mux.HandleFunc("/api/v3/episodeFile/", s.auth(s.handleEpisodeFile))
	s.mux.HandleFunc("/api/v3/history", s.auth(s.handleHistory))
	s.mux.HandleFunc("/api/v3/Items/", s.auth(s.handleJellyfinImage))
	s.mux.HandleFunc("/Items/", s.auth(s.handleJellyfinImage))
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-KEY")
		if key == "" {
			key = r.URL.Query().Get("apikey")
		}
		if key != s.cfg.APIKey {
			http.Error(w, "apikey invalid", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if err := s.requireMethod(r, http.MethodGet); err != nil {
		http.Error(w, err.Error(), http.StatusMethodNotAllowed)
		return
	}
	app := "JellyfinBazarr"
	if strings.Contains(strings.ToLower(r.URL.Path), "radarr") {
		app = "Radarr"
	}
	writeJSON(w, s.adapter.Status(app))
}

func (s *Server) handleTags(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.adapter.Tags())
}

func (s *Server) handleLanguageProfiles(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.adapter.LanguageProfiles())
}

func (s *Server) handleQualityProfiles(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.adapter.QualityProfiles())
}

func (s *Server) handleCommand(w http.ResponseWriter, r *http.Request) {
	if err := s.requireMethod(r, http.MethodPost); err != nil {
		http.Error(w, err.Error(), http.StatusMethodNotAllowed)
		return
	}
	var payload struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&payload)
	writeJSON(w, s.adapter.Command(payload.Name))
}

func (s *Server) handleFilesystem(w http.ResponseWriter, r *http.Request) {
	if err := s.requireMethod(r, http.MethodGet); err != nil {
		http.Error(w, err.Error(), http.StatusMethodNotAllowed)
		return
	}
	includeFiles := parseBool(r.URL.Query().Get("includeFiles"))
	entries, err := s.adapter.Filesystem(r.Context(), r.URL.Query().Get("path"), includeFiles)
	if err != nil {
		log.Printf("filesystem: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, entries)
}

func (s *Server) handleRootFolders(w http.ResponseWriter, r *http.Request) {
	roots, err := s.adapter.RootFolders(r.Context())
	if err != nil {
		log.Printf("rootfolder: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, roots)
}

func (s *Server) handleMovies(w http.ResponseWriter, r *http.Request) {
	movies, err := s.adapter.Movies(r.Context())
	if err != nil {
		log.Printf("movie: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, movies)
}

func (s *Server) handleMovie(w http.ResponseWriter, r *http.Request) {
	if strings.TrimPrefix(r.URL.Path, "/api/v3/movie") == "/" {
		s.handleMovies(w, r)
		return
	}
	id, ok := pathID(r.URL.Path, "/api/v3/movie/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	movie, found, err := s.adapter.Movie(r.Context(), id)
	if err != nil {
		log.Printf("movie/%d: %v", id, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, movie)
}

func (s *Server) handleSeries(w http.ResponseWriter, r *http.Request) {
	series, err := s.adapter.Series(r.Context())
	if err != nil {
		log.Printf("series: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, series)
}

func (s *Server) handleSeriesOne(w http.ResponseWriter, r *http.Request) {
	if strings.TrimPrefix(r.URL.Path, "/api/v3/series") == "/" {
		s.handleSeries(w, r)
		return
	}
	id, ok := pathID(r.URL.Path, "/api/v3/series/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	series, found, err := s.adapter.SeriesOne(r.Context(), id)
	if err != nil {
		log.Printf("series/%d: %v", id, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, series)
}

func (s *Server) handleEpisodes(w http.ResponseWriter, r *http.Request) {
	seriesID, err := strconv.Atoi(r.URL.Query().Get("seriesId"))
	if err != nil {
		http.Error(w, "seriesId is required", http.StatusBadRequest)
		return
	}
	episodes, err := s.adapter.Episodes(r.Context(), seriesID)
	if err != nil {
		log.Printf("episode: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, episodes)
}

func (s *Server) handleEpisode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r.URL.Path, "/api/v3/episode/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	episode, found, err := s.adapter.Episode(r.Context(), id)
	if err != nil {
		log.Printf("episode/%d: %v", id, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, episode)
}

func (s *Server) handleEpisodeFiles(w http.ResponseWriter, r *http.Request) {
	seriesID, err := strconv.Atoi(r.URL.Query().Get("seriesId"))
	if err != nil {
		http.Error(w, "seriesId is required", http.StatusBadRequest)
		return
	}
	files, err := s.adapter.EpisodeFiles(r.Context(), seriesID)
	if err != nil {
		log.Printf("episodeFile: %v", err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, files)
}

func (s *Server) handleEpisodeFile(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r.URL.Path, "/api/v3/episodeFile/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	file, found, err := s.adapter.EpisodeFile(r.Context(), id)
	if err != nil {
		log.Printf("episodeFile/%d: %v", id, err)
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, file)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.adapter.History())
}

func (s *Server) handleJellyfinImage(w http.ResponseWriter, r *http.Request) {
	target, ok := s.adapter.JellyfinImageURL(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) requireMethod(r *http.Request, method string) error {
	if r.Method != method {
		return errors.New("method not allowed")
	}
	return nil
}

func pathID(path, prefix string) (int, bool) {
	if !strings.HasPrefix(path, prefix) {
		return 0, false
	}
	raw := strings.Trim(strings.TrimPrefix(path, prefix), "/")
	if raw == "" {
		return 0, false
	}
	return atoiID(raw)
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func redactQuery(raw string) string {
	if raw == "" {
		return ""
	}
	parts := strings.Split(raw, "&")
	for i, part := range parts {
		key, _, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		if strings.EqualFold(key, "apikey") || strings.EqualFold(key, "api_key") {
			parts[i] = key + "=***"
		}
	}
	return strings.Join(parts, "&")
}

func normalizeBasePath(path string) string {
	for {
		switch {
		case strings.HasPrefix(path, "/api/v3/api/v3/"):
			path = strings.TrimPrefix(path, "/api/v3")
		case strings.HasPrefix(path, "/api/v3/api/"):
			path = strings.TrimPrefix(path, "/api/v3")
		case strings.HasPrefix(path, "/api/api/v3/"):
			path = strings.TrimPrefix(path, "/api")
		case strings.HasPrefix(path, "/api/api/"):
			path = strings.TrimPrefix(path, "/api")
		default:
			return path
		}
	}
}
