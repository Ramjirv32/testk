package storage

import (
	"context"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Object storage (MinIO / any S3-compatible endpoint).
//
// The API container's filesystem is ephemeral, so anything a user uploads or
// a scraper produces must live here instead of ./uploads or ./qs. When the
// endpoint is not configured the package reports Enabled() == false and the
// callers keep their local-file fallback (useful for `go run` during
// development).
//
// Configuration (environment):
//
//	MINIO_ENDPOINT    host:port, no scheme (e.g. 127.0.0.1:10000)
//	MINIO_ACCESS_KEY  access key
//	MINIO_SECRET_KEY  secret key
//	MINIO_BUCKET      bucket name (default "tru-storage")
//	MINIO_USE_SSL     true|false (default false)
//	MINIO_REGION      optional, default us-east-1
//	MINIO_PREFIX      optional object-key prefix (e.g. "prod")
//	PUBLIC_API_URL    public base of this API, used to build absolute file URLs

var (
	mu         sync.RWMutex
	client     *minio.Client
	bucket     string
	prefix     string
	enabled    bool
	initErr    error
	initCalled bool
)

// Init connects to MinIO once. A missing endpoint is not an error: storage is
// simply disabled and callers fall back to the local filesystem.
func Init(ctx context.Context) error {
	mu.Lock()
	defer mu.Unlock()
	if initCalled {
		return initErr
	}
	initCalled = true

	endpoint := strings.TrimSpace(os.Getenv("MINIO_ENDPOINT"))
	if endpoint == "" {
		log.Println(" Object storage disabled (MINIO_ENDPOINT not set) — using local disk")
		return nil
	}
	// Tolerate a scheme in the endpoint, which is a common copy/paste mistake.
	endpoint = strings.TrimPrefix(strings.TrimPrefix(endpoint, "https://"), "http://")

	bucket = strings.TrimSpace(os.Getenv("MINIO_BUCKET"))
	if bucket == "" {
		bucket = "tru-storage"
	}
	prefix = strings.Trim(strings.TrimSpace(os.Getenv("MINIO_PREFIX")), "/")

	useSSL := strings.EqualFold(strings.TrimSpace(os.Getenv("MINIO_USE_SSL")), "true")
	region := strings.TrimSpace(os.Getenv("MINIO_REGION"))

	cl, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(os.Getenv("MINIO_ACCESS_KEY"), os.Getenv("MINIO_SECRET_KEY"), ""),
		Secure: useSSL,
		Region: region,
	})
	if err != nil {
		initErr = fmt.Errorf("minio client: %w", err)
		return initErr
	}

	probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	exists, err := cl.BucketExists(probeCtx, bucket)
	if err != nil {
		initErr = fmt.Errorf("minio bucket check: %w", err)
		return initErr
	}
	if !exists {
		if err := cl.MakeBucket(probeCtx, bucket, minio.MakeBucketOptions{Region: region}); err != nil {
			// Two replicas can race on first boot; if the other one created it,
			// continue instead of disabling storage on this pod.
			if ok, checkErr := cl.BucketExists(probeCtx, bucket); checkErr != nil || !ok {
				initErr = fmt.Errorf("minio create bucket %s: %w", bucket, err)
				return initErr
			}
		} else {
			log.Printf(" Object storage: created bucket %q", bucket)
		}
	}

	client = cl
	enabled = true
	log.Printf(" Object storage ready: %s/%s", endpoint, bucket)
	return nil
}

// Enabled reports whether an object store is configured and reachable.
func Enabled() bool {
	mu.RLock()
	defer mu.RUnlock()
	return enabled
}

// BucketName returns the configured bucket ("" when disabled).
func BucketName() string {
	mu.RLock()
	defer mu.RUnlock()
	return bucket
}

func objectKey(name string) string {
	name = strings.TrimPrefix(name, "/")
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}

// Put streams an object into the bucket. size may be -1 when unknown.
func Put(ctx context.Context, name string, r io.Reader, size int64, contentType string) error {
	mu.RLock()
	cl, ok := client, enabled
	mu.RUnlock()
	if !ok {
		return fmt.Errorf("object storage is not configured")
	}
	_, err := cl.PutObject(ctx, bucket, objectKey(name), r, size, minio.PutObjectOptions{ContentType: contentType})
	return err
}

// PutBytes is a convenience wrapper for small payloads (JSON, logs).
func PutBytes(ctx context.Context, name string, data []byte, contentType string) error {
	return Put(ctx, name, strings.NewReader(string(data)), int64(len(data)), contentType)
}

// Get opens an object for reading.
func Get(ctx context.Context, name string) (*minio.Object, error) {
	mu.RLock()
	cl, ok := client, enabled
	mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("object storage is not configured")
	}
	obj, err := cl.GetObject(ctx, bucket, objectKey(name), minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	// GetObject is lazy; stat forces the request so a missing key fails here.
	if _, err := obj.Stat(); err != nil {
		obj.Close()
		return nil, err
	}
	return obj, nil
}

// Stat returns metadata for an object.
func Stat(ctx context.Context, name string) (minio.ObjectInfo, error) {
	mu.RLock()
	cl, ok := client, enabled
	mu.RUnlock()
	if !ok {
		return minio.ObjectInfo{}, fmt.Errorf("object storage is not configured")
	}
	return cl.StatObject(ctx, bucket, objectKey(name), minio.StatObjectOptions{})
}

// Remove deletes an object (missing keys are not an error).
func Remove(ctx context.Context, name string) error {
	mu.RLock()
	cl, ok := client, enabled
	mu.RUnlock()
	if !ok {
		return fmt.Errorf("object storage is not configured")
	}
	return cl.RemoveObject(ctx, bucket, objectKey(name), minio.RemoveObjectOptions{})
}

// List returns object keys under a prefix, newest first is not guaranteed.
func List(ctx context.Context, p string) ([]string, error) {
	mu.RLock()
	cl, ok := client, enabled
	mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("object storage is not configured")
	}
	out := make([]string, 0)
	for obj := range cl.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: objectKey(p), Recursive: true}) {
		if obj.Err != nil {
			return nil, obj.Err
		}
		out = append(out, strings.TrimPrefix(obj.Key, objectKey("")))
	}
	return out, nil
}

// DownloadToFile writes an object to dest (creating parent dirs). Used by the
// QS importer when the artifact is no longer on the container's disk.
func DownloadToFile(ctx context.Context, name, dest string) error {
	obj, err := Get(ctx, name)
	if err != nil {
		return err
	}
	defer obj.Close()
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, obj)
	return err
}

// PublicAPIBase returns PUBLIC_API_URL without a trailing slash ("" if unset).
func PublicAPIBase() string {
	return strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_API_URL")), "/")
}

// Handler serves objects under a key prefix (e.g. "uploads"), so existing
// /uploads/<file> URLs keep working while the bytes live in the bucket. When
// storage is disabled it falls back to the local directory of the same name.
func Handler(prefixName string) http.Handler {
	dir := strings.Trim(prefixName, "/")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name == "" || name == "." || strings.Contains(name, "..") {
			http.NotFound(w, r)
			return
		}
		key := dir + "/" + name

		if Enabled() {
			obj, err := Get(r.Context(), key)
			if err == nil {
				defer obj.Close()
				info, statErr := obj.Stat()
				if statErr == nil {
					ct := info.ContentType
					if ct == "" {
						ct = mime.TypeByExtension(filepath.Ext(name))
					}
					if ct == "" {
						ct = "application/octet-stream"
					}
					w.Header().Set("Content-Type", ct)
					w.Header().Set("Content-Length", strconv.FormatInt(info.Size, 10))
					w.Header().Set("Cache-Control", "public, max-age=604800, stale-while-revalidate=86400")
					_, _ = io.Copy(w, obj)
					return
				}
			}
		}
		// Local fallback (development / storage not configured).
		http.ServeFile(w, r, filepath.Join(dir, name))
	})
}
