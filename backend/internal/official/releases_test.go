package official

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOfficialSources(t *testing.T) {
	for arch, want := range map[string]string{"amd64": "mihomo-linux-amd64-v1-v1.19.35.gz", "arm64": "mihomo-linux-arm64-v1.19.35.gz"} {
		if name, err := CoreName("v1.19.35", arch); err != nil || name != want {
			t.Fatal(name, err)
		}
	}
	for _, bad := range []string{"latest", "../v1.2.3", "https://example.org", "v1.0.0-beta"} {
		if _, err := CoreName(bad, "amd64"); err == nil {
			t.Fatal(bad)
		}
	}
	c := Client(7899)
	for _, u := range []string{"http://github.com", "https://example.org/file", "https://github.com.example.org/"} {
		r, _ := http.NewRequest("GET", u, nil)
		if c.CheckRedirect(r, nil) == nil {
			t.Fatal(u)
		}
	}
	proxy, _ := c.Transport.(*http.Transport).Proxy(nil)
	if proxy.String() != "http://127.0.0.1:7899" || Client(0).Transport.(*http.Transport).Proxy != nil {
		t.Fatal("proxy")
	}
}

func TestDigestAndVersionFiltering(t *testing.T) {
	ctx := context.Background()
	data := "database"
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))
	c := Client(0)
	c.Transport = transport(func(req *http.Request) (*http.Response, error) {
		body := data
		switch req.URL.String() {
		case "https://api.github.com/repos/MetaCubeX/mihomo/releases/latest":
			body = fmt.Sprintf(`{"tag_name":"v1.2.4","assets":[{"name":"mihomo-linux-amd64-v1-v1.2.4.gz","digest":"%s","size":8}]}`, digest)
		case "https://api.github.com/repos/MetaCubeX/mihomo/releases?per_page=20":
			body = fmt.Sprintf(`[{"tag_name":"v1.2.3","assets":[{"name":"mihomo-linux-amd64-v1-v1.2.3.gz","digest":"%s","size":8}]},{"tag_name":"v1.0.0","prerelease":true},{"tag_name":"beta"}]`, digest)
		case "https://api.github.com/repos/MetaCubeX/meta-rules-dat/releases/tags/latest":
			body = fmt.Sprintf(`{"tag_name":"latest","assets":[{"name":"GeoLite2-ASN.mmdb","digest":"%s","size":8}]}`, digest)
		case GeoBase + "GeoLite2-ASN.mmdb":
		default:
			t.Fatal(req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	versions, err := Versions(ctx, c, "amd64")
	if err != nil || strings.Join(versions, ",") != "v1.2.4,v1.2.3" {
		t.Fatal(err, versions)
	}
	r, err := Lookup(ctx, c, Geo, "latest")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var events []Progress
	ctx = WithProgress(ctx, func(p Progress) { events = append(events, p) })
	if err = r.Database(ctx, c, "ASN.mmdb", filepath.Join(dir, "ok")); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[0].Total != 8 || events[1].Bytes != 8 || events[2].Stage != "正在校验文件" {
		t.Fatal(events)
	}
	data = "tampered"
	if err = r.Database(ctx, c, "ASN.mmdb", filepath.Join(dir, "bad")); err == nil {
		t.Fatal("digest mismatch accepted")
	}
	if err = r.Database(ctx, c, "../ASN.mmdb", filepath.Join(dir, "other")); err == nil {
		t.Fatal("invalid database name")
	}
}

func TestRejectNonELF(t *testing.T) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write([]byte("invalid binary"))
	w.Close()
	path := filepath.Join(t.TempDir(), "candidate")
	if err := os.WriteFile(path+".gz", b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := unpack(path+".gz", "amd64", path); err == nil {
		t.Fatal("not an executable")
	}
}

// Explicit opt-in for release checks. Never execute the downloaded files.
func TestLiveOfficialAssets(t *testing.T) {
	if os.Getenv("CHECK_OFFICIAL_ASSETS") != "1" {
		t.Skip("manual GitHub integration check")
	}
	ctx := context.Background()
	client := Client(0)
	defer client.CloseIdleConnections()
	dir := t.TempDir()
	t.Run("versions", func(t *testing.T) {
		versions, err := Versions(ctx, client, "amd64")
		if err != nil {
			t.Fatal(err)
		}
		t.Log(versions)
	})
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			if err := DownloadCore(ctx, client, "v1.19.35", arch, filepath.Join(dir, arch)); err != nil {
				t.Fatal(err)
			}
		})
	}
	r, err := Lookup(ctx, client, Geo, "latest")
	if err != nil {
		t.Fatal(err)
	}
	for name := range GeoFiles {
		t.Run(name, func(t *testing.T) {
			if err := r.Database(ctx, client, name, filepath.Join(dir, name)); err != nil {
				t.Fatal(err)
			}
		})
	}
}
