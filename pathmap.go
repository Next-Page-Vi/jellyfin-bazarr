package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func applyPathMappings(path string, mappings []PathMapping) string {
	if path == "" {
		return ""
	}
	best := PathMapping{}
	for _, mapping := range mappings {
		if path == mapping.From || strings.HasPrefix(path, mapping.From+"/") || strings.HasPrefix(path, mapping.From+"\\") {
			if len(mapping.From) > len(best.From) {
				best = mapping
			}
		}
	}
	if best.From == "" {
		return path
	}
	suffix := strings.TrimPrefix(path, best.From)
	suffix = strings.TrimLeft(suffix, `/\`)
	if suffix == "" {
		return best.To
	}
	return filepath.Join(best.To, suffix)
}

func fileSize(path string) int64 {
	if path == "" {
		return 0
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return 0
	}
	return info.Size()
}

func pathExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

func externalSubtitleCount(mediaPath string) int {
	if mediaPath == "" {
		return 0
	}
	base := strings.TrimSuffix(filepath.Base(mediaPath), filepath.Ext(mediaPath))
	entries, err := os.ReadDir(filepath.Dir(mediaPath))
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if !isSubtitleExt(ext) {
			continue
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if stem == base || strings.HasPrefix(stem, base+".") {
			count++
		}
	}
	return count
}

func isSubtitleExt(ext string) bool {
	switch ext {
	case ".srt", ".ass", ".ssa", ".vtt", ".sub":
		return true
	default:
		return false
	}
}

func dirname(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Dir(path)
}

func cleanRoot(path string) string {
	path = strings.TrimRight(path, `/\`)
	if runtime.GOOS == "windows" {
		return path
	}
	if path == "" {
		return "/"
	}
	return path
}
