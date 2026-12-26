// Package official resolves only named MetaCubeX assets. Both the image builder
// and the panel verify release metadata before using a downloaded file.
package official

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	Core    = "mihomo"
	Geo     = "meta-rules-dat"
	GeoBase = "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/"
)

var GeoFiles = map[string]string{
	"geoip.dat": "geoip.dat", "geosite.dat": "geosite.dat",
	"geoip.metadb": "geoip.metadb", "ASN.mmdb": "GeoLite2-ASN.mmdb",
}

var stable = regexp.MustCompile(`^v[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)

type asset struct {
	Name, Digest string
	Size         int64
}
type Release struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []asset
}

func CoreName(version, arch string) (string, error) {
	if !stable.MatchString(version) {
		return "", fmt.Errorf("请指定稳定版版本号，例如 v1.19.35")
	}
	switch arch {
	case "amd64":
		arch = "amd64-v1"
	case "arm64":
	default:
		return "", fmt.Errorf("暂不支持 %s 架构", arch)
	}
	return "mihomo-linux-" + arch + "-" + version + ".gz", nil
}

func Client(port int) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.DisableCompression = true
	if port > 0 {
		t.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", port)})
	}
	return &http.Client{Transport: t, Timeout: 2 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || r.URL.User != nil {
			return fmt.Errorf("不允许的重定向")
		}
		switch r.URL.Host {
		case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
		return fmt.Errorf("非官方资源地址")
	}}
}

func get(ctx context.Context, c *http.Client, link string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Clash-One-Updater")
	resp, err := c.Do(req)
	if err != nil {
		// Redirect URLs can contain temporary download credentials.
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("无法访问 GitHub 官方源，请检查网络或更新代理设置")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub 返回 HTTP %d，请检查版本、访问限制或稍后重试", resp.StatusCode)
	}
	return resp.Body, nil
}

func metadata(ctx context.Context, c *http.Client, path string, v any) error {
	b, err := get(ctx, c, "https://api.github.com/repos/MetaCubeX/"+path)
	if err != nil {
		return err
	}
	defer b.Close()
	return json.NewDecoder(io.LimitReader(b, 12<<20)).Decode(v)
}

func (r Release) find(name string) (asset, error) {
	for _, a := range r.Assets {
		if a.Name != name {
			continue
		}
		digest, err := hex.DecodeString(strings.TrimPrefix(a.Digest, "sha256:"))
		if strings.HasPrefix(a.Digest, "sha256:") && err == nil && len(digest) == 32 && a.Size > 0 && a.Size <= 128<<20 {
			return a, nil
		}
	}
	return asset{}, fmt.Errorf("缺少可校验的官方文件 %s", name)
}

func Versions(ctx context.Context, c *http.Client, arch string) ([]string, error) {
	var latest Release
	if err := metadata(ctx, c, Core+"/releases/latest", &latest); err != nil {
		return nil, err
	}
	name, err := CoreName(latest.Tag, arch)
	if err != nil || latest.Draft || latest.Prerelease {
		return nil, fmt.Errorf("官方最新版信息无效")
	}
	if _, err = latest.find(name); err != nil {
		return nil, fmt.Errorf("官方最新版缺少适用的内核：%w", err)
	}
	var releases []Release
	if err := metadata(ctx, c, Core+"/releases?per_page=20", &releases); err != nil {
		return nil, err
	}
	versions := []string{latest.Tag}
	for _, r := range releases {
		name, err := CoreName(r.Tag, arch)
		if err != nil || r.Draft || r.Prerelease {
			continue
		}
		if _, err = r.find(name); err == nil && r.Tag != latest.Tag {
			versions = append(versions, r.Tag)
		}
	}

	return versions, nil
}

func Lookup(ctx context.Context, c *http.Client, repo, tag string) (Release, error) {
	var r Release
	if !((repo == Core && stable.MatchString(tag)) || (repo == Geo && tag == "latest")) {
		return r, fmt.Errorf("无效的更新来源或版本")
	}
	if err := metadata(ctx, c, repo+"/releases/tags/"+tag, &r); err != nil {
		return r, err
	}
	if r.Tag != tag || r.Draft || (repo == Core && r.Prerelease) {
		return r, fmt.Errorf("官方版本信息不匹配")
	}
	return r, nil
}

// Write to a newly created staging file, never directly to the active file.
func (r Release) download(ctx context.Context, c *http.Client, repo, name, dst string) error {
	a, err := r.find(name)
	if err != nil {
		return err
	}
	b, err := get(ctx, c, "https://github.com/MetaCubeX/"+repo+"/releases/download/"+r.Tag+"/"+name)
	if err != nil {
		return err
	}
	defer b.Close()
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	h := sha256.New()
	m := &meter{ctx: ctx, p: Progress{Stage: "正在下载", Total: a.Size}, last: time.Now()}
	Report(ctx, m.p)
	n, err := io.Copy(io.MultiWriter(f, h, m), io.LimitReader(b, a.Size+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	Stage(ctx, "正在校验文件")
	if n != a.Size || "sha256:"+hex.EncodeToString(h.Sum(nil)) != a.Digest {
		return fmt.Errorf("%s 大小或 SHA-256 校验失败", name)
	}
	return nil
}

func (r Release) Database(ctx context.Context, c *http.Client, name, dst string) error {
	remote, ok := GeoFiles[name]
	if !ok || r.Tag != "latest" {
		return fmt.Errorf("未知数据库")
	}
	return r.download(ctx, c, Geo, remote, dst)
}

func DownloadCore(ctx context.Context, c *http.Client, tag, arch, dst string) error {
	name, err := CoreName(tag, arch)
	if err != nil {
		return err
	}
	r, err := Lookup(ctx, c, Core, tag)
	if err != nil {
		return err
	}
	if err = r.download(ctx, c, Core, name, dst+".gz"); err != nil {
		return err
	}
	defer os.Remove(dst + ".gz")
	Stage(ctx, "正在解压内核")
	return unpack(dst+".gz", arch, dst)
}

func unpack(src, arch, dst string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	const limit = 160 << 20
	n, err := io.Copy(out, io.LimitReader(gz, limit+1))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n > limit {
		return fmt.Errorf("解压后的内核过大")
	}
	binary, err := elf.Open(dst)
	if err != nil {
		return fmt.Errorf("无效的 Linux 内核文件")
	}
	defer binary.Close()
	if binary.Class != elf.ELFCLASS64 || (arch == "amd64" && binary.Machine != elf.EM_X86_64) || (arch == "arm64" && binary.Machine != elf.EM_AARCH64) {
		return fmt.Errorf("下载的内核与目标架构不匹配")
	}
	return nil
}
