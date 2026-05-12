//go:build live

package main

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLiveJellyfinAdapter(t *testing.T) {
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("JELLYFIN_USER_ID") == "" {
		t.Fatal("JELLYFIN_USER_ID is required for live tests")
	}
	adapter := NewAdapter(cfg, NewJellyfinClient(cfg))
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	roots, err := adapter.RootFolders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(roots) == 0 {
		t.Fatal("expected root folders")
	}

	movies, err := adapter.Movies(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(movies) == 0 {
		t.Fatal("expected movies")
	}
	movieFile, ok := movies[0]["movieFile"].(map[string]any)
	if !ok || movieFile["path"] == "" || movieFile["size"] == int64(0) {
		t.Fatalf("first movie has incomplete movieFile: %#v", movies[0])
	}

	series, err := adapter.Series(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(series) == 0 {
		t.Fatal("expected series")
	}
	seriesID, ok := series[0]["id"].(int)
	if !ok || seriesID == 0 {
		t.Fatalf("first series has invalid id: %#v", series[0]["id"])
	}
	episodes, err := adapter.Episodes(ctx, seriesID)
	if err != nil {
		t.Fatal(err)
	}
	if len(episodes) == 0 {
		t.Fatal("expected episodes for first series")
	}
}
