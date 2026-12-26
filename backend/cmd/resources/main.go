// Download the offline resources on BUILDPLATFORM, without running TARGETARCH code.
package main

import (
	"context"
	"log"
	"os"
	"path/filepath"

	"mihomo-verge/internal/official"
)

func main() {
	if len(os.Args) != 4 {
		log.Fatal("usage: resources VERSION ARCH DEST")
	}
	dir := os.Args[3]
	geo := filepath.Join(dir, "geo")
	if err := os.MkdirAll(geo, 0755); err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	c := official.Client(0)
	if err := official.DownloadCore(ctx, c, os.Args[1], os.Args[2], filepath.Join(dir, "mihomo")); err != nil {
		log.Fatal(err)
	}
	r, err := official.Lookup(ctx, c, official.Geo, "latest")
	if err != nil {
		log.Fatal(err)
	}
	for name := range official.GeoFiles {
		if err := r.Database(ctx, c, name, filepath.Join(geo, name)); err != nil {
			log.Fatal(err)
		}
	}
}
