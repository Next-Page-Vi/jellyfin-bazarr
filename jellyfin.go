package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type JellyfinClient struct {
	baseURL string
	apiKey  string
	userID  string
	debug   bool
	http    *http.Client
}

func NewJellyfinClient(cfg Config) *JellyfinClient {
	return &JellyfinClient{
		baseURL: strings.TrimRight(cfg.JellyfinURL, "/"),
		apiKey:  cfg.JellyfinAPIKey,
		userID:  cfg.JellyfinUserID,
		debug:   cfg.Debug,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *JellyfinClient) UserID(ctx context.Context) (string, error) {
	if c.userID != "" {
		return c.userID, nil
	}
	var users []struct {
		ID string `json:"Id"`
	}
	if err := c.get(ctx, "/Users", nil, &users); err != nil {
		return "", err
	}
	if len(users) == 0 || users[0].ID == "" {
		return "", fmt.Errorf("no Jellyfin users returned")
	}
	c.userID = users[0].ID
	return c.userID, nil
}

func (c *JellyfinClient) Movies(ctx context.Context) ([]JFItem, error) {
	userID, err := c.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var res jfItemsResponse
	q := commonItemsQuery()
	q.Set("IncludeItemTypes", "Movie")
	q.Set("Recursive", "true")
	if err := c.get(ctx, "/Users/"+url.PathEscape(userID)+"/Items", q, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

func (c *JellyfinClient) Series(ctx context.Context) ([]JFItem, error) {
	userID, err := c.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var res jfItemsResponse
	q := commonItemsQuery()
	q.Set("IncludeItemTypes", "Series")
	q.Set("Recursive", "true")
	if err := c.get(ctx, "/Users/"+url.PathEscape(userID)+"/Items", q, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

func (c *JellyfinClient) Episodes(ctx context.Context, seriesID string) ([]JFItem, error) {
	userID, err := c.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var res jfItemsResponse
	q := commonItemsQuery()
	q.Set("userId", userID)
	q.Set("isMissing", "false")
	if err := c.get(ctx, "/Shows/"+url.PathEscape(seriesID)+"/Episodes", q, &res); err != nil {
		return nil, err
	}
	return res.Items, nil
}

func (c *JellyfinClient) Libraries(ctx context.Context) ([]JFLibrary, error) {
	var libs []JFLibrary
	if err := c.get(ctx, "/Library/VirtualFolders", nil, &libs); err != nil {
		return nil, err
	}
	return libs, nil
}

func (c *JellyfinClient) PlaybackInfo(ctx context.Context, itemID string) ([]JFMediaSource, error) {
	var res struct {
		MediaSources []JFMediaSource `json:"MediaSources"`
	}
	if err := c.get(ctx, "/Items/"+url.PathEscape(itemID)+"/PlaybackInfo", nil, &res); err != nil {
		return nil, err
	}
	return res.MediaSources, nil
}

func (c *JellyfinClient) get(ctx context.Context, path string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("api_key", c.apiKey)
	endpoint := c.baseURL + path
	if encoded := q.Encode(); encoded != "" {
		endpoint += "?" + encoded
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if c.debug {
		safeQuery := req.URL.Query()
		if safeQuery.Has("api_key") {
			safeQuery.Set("api_key", "***")
		}
		safeURL := *req.URL
		safeURL.RawQuery = safeQuery.Encode()
		log.Printf("jellyfin request method=%s url=%s", req.Method, safeURL.String())
	}
	res, err := c.http.Do(req)
	if err != nil {
		if c.debug {
			log.Printf("jellyfin error path=%s err=%v", path, err)
		}
		return err
	}
	defer res.Body.Close()
	if c.debug {
		log.Printf("jellyfin response path=%s status=%s", path, res.Status)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("jellyfin %s returned %s", path, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func commonItemsQuery() url.Values {
	q := url.Values{}
	q.Set("Fields", strings.Join([]string{
		"ProviderIds",
		"OriginalTitle",
		"ProductionYear",
		"Path",
		"Overview",
		"PremiereDate",
		"RunTimeTicks",
		"MediaSources",
		"MediaStreams",
		"ParentId",
		"ParentIndexNumber",
		"IndexNumber",
		"Genres",
		"DateCreated",
		"UserDataPlayCount",
		"UserDataLastPlayedDate",
	}, ","))
	return q
}

type jfItemsResponse struct {
	Items []JFItem `json:"Items"`
}

type JFItem struct {
	ID                string            `json:"Id"`
	Name              string            `json:"Name"`
	OriginalTitle     string            `json:"OriginalTitle"`
	Type              string            `json:"Type"`
	ParentID          string            `json:"ParentId"`
	SeriesID          string            `json:"SeriesId"`
	SeriesName        string            `json:"SeriesName"`
	Path              string            `json:"Path"`
	Overview          string            `json:"Overview"`
	PremiereDate      string            `json:"PremiereDate"`
	DateCreated       string            `json:"DateCreated"`
	ProductionYear    int               `json:"ProductionYear"`
	ProviderIDs       map[string]string `json:"ProviderIds"`
	ParentIndexNumber int               `json:"ParentIndexNumber"`
	IndexNumber       int               `json:"IndexNumber"`
	RunTimeTicks      int64             `json:"RunTimeTicks"`
	MediaSources      []JFMediaSource   `json:"MediaSources"`
	MediaStreams      []JFMediaStream   `json:"MediaStreams"`
	Genres            []string          `json:"Genres"`
	EndDate           string            `json:"EndDate"`
}

type JFMediaSource struct {
	ID           string          `json:"Id"`
	Path         string          `json:"Path"`
	Size         int64           `json:"Size"`
	Container    string          `json:"Container"`
	MediaStreams []JFMediaStream `json:"MediaStreams"`
}

type JFMediaStream struct {
	Type         string `json:"Type"`
	Codec        string `json:"Codec"`
	Language     string `json:"Language"`
	DisplayTitle string `json:"DisplayTitle"`
	Width        int    `json:"Width"`
	Height       int    `json:"Height"`
	Channels     int    `json:"Channels"`
}

type JFLibrary struct {
	ItemID         string `json:"ItemId"`
	Name           string `json:"Name"`
	CollectionType string `json:"CollectionType"`
	Locations      []string
	LibraryOptions struct {
		Enabled   *bool `json:"Enabled"`
		PathInfos []struct {
			Path        string `json:"Path"`
			NetworkPath string `json:"NetworkPath"`
		} `json:"PathInfos"`
	} `json:"LibraryOptions"`
}

func (l JFLibrary) Enabled() bool {
	return l.LibraryOptions.Enabled == nil || *l.LibraryOptions.Enabled
}

func (l JFLibrary) Paths() []string {
	var paths []string
	for _, path := range l.Locations {
		if path != "" {
			paths = append(paths, path)
		}
	}
	for _, info := range l.LibraryOptions.PathInfos {
		if info.NetworkPath != "" {
			paths = append(paths, info.NetworkPath)
		} else if info.Path != "" {
			paths = append(paths, info.Path)
		}
	}
	return paths
}
