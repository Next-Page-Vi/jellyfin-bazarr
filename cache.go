package main

import (
	"context"
	"sync"
	"time"
)

type Cache struct {
	mu       sync.Mutex
	ttl      time.Duration
	expires  time.Time
	movies   []JFItem
	series   []JFItem
	episodes map[string][]JFItem
	libs     []JFLibrary
}

func NewCache(ttl time.Duration) *Cache {
	return &Cache{ttl: ttl, episodes: map[string][]JFItem{}}
}

func (c *Cache) expired() bool {
	return time.Now().After(c.expires)
}

func (c *Cache) Movies(ctx context.Context, jf *JellyfinClient) ([]JFItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.expired() || c.movies == nil {
		items, err := jf.Movies(ctx)
		if err != nil {
			return nil, err
		}
		c.movies = items
		c.expires = time.Now().Add(c.ttl)
	}
	return c.movies, nil
}

func (c *Cache) Series(ctx context.Context, jf *JellyfinClient) ([]JFItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.expired() || c.series == nil {
		items, err := jf.Series(ctx)
		if err != nil {
			return nil, err
		}
		c.series = items
		c.expires = time.Now().Add(c.ttl)
	}
	return c.series, nil
}

func (c *Cache) Episodes(ctx context.Context, jf *JellyfinClient, seriesID string) ([]JFItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.expired() {
		c.episodes = map[string][]JFItem{}
		c.expires = time.Now().Add(c.ttl)
	}
	if items, ok := c.episodes[seriesID]; ok {
		return items, nil
	}
	items, err := jf.Episodes(ctx, seriesID)
	if err != nil {
		return nil, err
	}
	c.episodes[seriesID] = items
	return items, nil
}

func (c *Cache) Libraries(ctx context.Context, jf *JellyfinClient) ([]JFLibrary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.expired() || c.libs == nil {
		libs, err := jf.Libraries(ctx)
		if err != nil {
			return nil, err
		}
		c.libs = libs
		c.expires = time.Now().Add(c.ttl)
	}
	return c.libs, nil
}
