package qsranking

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gobackend/services/storage"
)

// QS artifacts live on disk while the scraper runs (the qs module writes
// there), but the API container's disk is ephemeral. Every run is mirrored to
// object storage, and the download/import paths fall back to the bucket when
// the local file no longer exists (e.g. after a restart).

func qsObjectKey(rel string) string {
	return "qs/" + filepath.ToSlash(strings.TrimPrefix(rel, "/"))
}

// MirrorQSArtifacts uploads <moduleDir>/<year>/**, logs/** and profiles/** to
// the object store. Best-effort: a failure is logged, never fatal.
func MirrorQSArtifacts(ctx context.Context, moduleDir string) bool {
	if !storage.Enabled() || moduleDir == "" {
		return false
	}
	allOK := true
	entries, err := os.ReadDir(moduleDir)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if _, err := strconv.Atoi(e.Name()); err != nil {
				continue // not a year folder
			}
			if !mirrorDir(ctx, filepath.Join(moduleDir, e.Name()), "qs/"+e.Name()) {
				allOK = false
			}
		}
	}
	if !mirrorDir(ctx, filepath.Join(moduleDir, "logs"), "qs/logs") {
		allOK = false
	}
	if !mirrorDir(ctx, filepath.Join(moduleDir, "profiles"), "qs/profiles") {
		allOK = false
	}
	if allOK {
		log.Printf(" QS artifacts mirrored to object storage (%s)", moduleDir)
	} else {
		log.Printf(" QS mirror incomplete; keeping local artifacts in %s", moduleDir)
	}
	return allOK
}

func mirrorDir(ctx context.Context, dir, keyPrefix string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		// A missing optional folder (logs/profiles) is not a failure.
		return os.IsNotExist(err)
	}
	ok := true
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		p := filepath.Join(dir, e.Name())
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		info, statErr := f.Stat()
		size := int64(-1)
		if statErr == nil {
			size = info.Size()
		}
		contentType := ""
		switch strings.ToLower(filepath.Ext(p)) {
		case ".json":
			contentType = "application/json"
		case ".log", ".txt":
			contentType = "text/plain; charset=utf-8"
		case ".html":
			contentType = "text/html; charset=utf-8"
		}
		if err := storage.Put(ctx, keyPrefix+"/"+e.Name(), f, size, contentType); err != nil {
			log.Printf(" QS mirror %s: %v", p, err)
			ok = false
		}
		f.Close()
	}
	return ok
}

// cleanupLocalArtifacts removes the scratch copies after a fully successful
// mirror. The bucket becomes the only durable store; update_meta.json, the
// source and the binary stay local because the scraper needs them to start.
func cleanupLocalArtifacts(moduleDir string) error {
	entries, err := os.ReadDir(moduleDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue // not a year folder
		}
		if err := os.RemoveAll(filepath.Join(moduleDir, e.Name())); err != nil {
			return err
		}
	}
	for _, sub := range []string{"logs", "profiles"} {
		dir := filepath.Join(moduleDir, sub)
		files, readErr := os.ReadDir(dir)
		if readErr != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			_ = os.Remove(filepath.Join(dir, f.Name()))
		}
	}
	return nil
}

// ReadQSArtifact reads a local artifact, falling back to the object store when
// the file is gone (container restart / new replica).
func ReadQSArtifact(ctx context.Context, moduleDir, localPath string) ([]byte, error) {
	if data, err := os.ReadFile(localPath); err == nil {
		return data, nil
	} else if !storage.Enabled() {
		return nil, err
	}
	rel, relErr := filepath.Rel(moduleDir, localPath)
	if relErr != nil {
		return nil, relErr
	}
	obj, err := storage.Get(ctx, qsObjectKey(rel))
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	return io.ReadAll(obj)
}

// ReadQSLog reads the current run log, falling back to the bucket.
func ReadQSLog(ctx context.Context, logPath string) ([]byte, error) {
	if data, err := os.ReadFile(logPath); err == nil {
		return data, nil
	} else if !storage.Enabled() {
		return nil, err
	}
	obj, err := storage.Get(ctx, "qs/logs/"+filepath.Base(logPath))
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	return io.ReadAll(obj)
}

// LatestQSArtifactFromStorage downloads the newest <qs>/<year>/<filename> to a
// temp file and returns it. Used by ImportDefaultRankings when the local qs
// workspace is empty (fresh container).
func LatestQSArtifactFromStorage(ctx context.Context, filename string) (string, int, error) {
	if !storage.Enabled() {
		return "", 0, fmt.Errorf("object storage is not configured")
	}
	keys, err := storage.List(ctx, "qs/")
	if err != nil {
		return "", 0, err
	}
	bestYear := 0
	bestKey := ""
	for _, key := range keys {
		if filepath.Base(key) != filename {
			continue
		}
		parts := strings.Split(strings.TrimPrefix(key, "qs/"), "/")
		if len(parts) != 2 {
			continue
		}
		year, convErr := strconv.Atoi(parts[0])
		if convErr != nil || year < 2000 {
			continue
		}
		if year > bestYear {
			bestYear = year
			bestKey = key
		}
	}
	if bestKey == "" {
		return "", 0, fmt.Errorf("no %s artifact in object storage", filename)
	}
	dest := filepath.Join(os.TempDir(), "qs-artifacts", strconv.Itoa(bestYear), filename)
	if err := storage.DownloadToFile(ctx, bestKey, dest); err != nil {
		return "", 0, err
	}
	return dest, bestYear, nil
}

// MirrorQSArtifactsAsync runs the mirror in the background with a bound.
func MirrorQSArtifactsAsync(moduleDir string) {
	if !storage.Enabled() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		if MirrorQSArtifacts(ctx, moduleDir) {
			if err := cleanupLocalArtifacts(moduleDir); err != nil {
				log.Printf(" QS local cleanup after mirror failed: %v", err)
			} else {
				log.Printf(" QS local scratch removed; object storage is the only copy")
			}
		}
	}()
}
