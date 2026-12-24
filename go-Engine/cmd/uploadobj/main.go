package main

import (
	"context"
	"flag"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func main() {
	endpoint := flag.String("endpoint", "127.0.0.1:9000", "host:port")
	access := flag.String("access", "", "access key")
	secret := flag.String("secret", "", "secret key")
	bucket := flag.String("bucket", "tru-storage", "bucket")
	prefix := flag.String("prefix", "data", "key prefix")
	dir := flag.String("dir", "", "local directory to upload")
	flag.Parse()
	if *dir == "" {
		log.Fatal("-dir is required")
	}
	cl, err := minio.New(*endpoint, &minio.Options{Creds: credentials.NewStaticV4(*access, *secret, ""), Secure: false})
	if err != nil {
		log.Fatal(err)
	}
	entries, err := os.ReadDir(*dir)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	n := 0
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p := filepath.Join(*dir, e.Name())
		key := strings.Trim(*prefix, "/") + "/" + strings.ReplaceAll(filepath.ToSlash(*dir), "\\", "/") + "/" + e.Name()
		// *dir already includes year/country/college; strip a leading ./ or /.
		key = strings.Trim(*prefix, "/") + "/" + strings.TrimLeft(strings.TrimPrefix(filepath.ToSlash(*dir), "./"), "/") + "/" + e.Name()
		_, err := cl.FPutObject(ctx, *bucket, key, p, minio.PutObjectOptions{ContentType: "application/json"})
		if err != nil {
			log.Printf("upload %s: %v", key, err)
			continue
		}
		log.Printf("uploaded %s", key)
		n++
	}
	log.Printf("done: %d objects", n)
}
