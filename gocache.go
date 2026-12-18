package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"
)

type cacheFile struct {
	path  string
	size  int64
	mtime time.Time
}

type trimResult struct {
	BeforeGB, AfterGB float64
	Deleted           int
}

// trimGoCache deletes least recently used entries (Go refreshes mtime on use)
// down to capGB, never ones used within protect so running builds keep theirs.
func trimGoCache(dir string, capGB float64, protect time.Duration) (trimResult, error) {
	var files []cacheFile
	var total int64
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		switch d.Name() {
		case "README", "trim.txt", "testexpire.txt":
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		files = append(files, cacheFile{p, info.Size(), info.ModTime()})
		total += info.Size()
		return nil
	})
	res := trimResult{BeforeGB: float64(total) / gib, AfterGB: float64(total) / gib}
	if err != nil {
		return res, err
	}
	limit := int64(capGB * gib)
	if total <= limit {
		return res, nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mtime.Before(files[j].mtime) })
	cutoff := time.Now().Add(-protect)
	for _, f := range files {
		if total <= limit || f.mtime.After(cutoff) {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
			res.Deleted++
		}
	}
	res.AfterGB = float64(total) / gib
	return res, nil
}
