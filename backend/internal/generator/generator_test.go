package generator

import (
	"strings"
	"testing"

	"mihomo-verge/internal/store"
)

func TestGeoUpdateSources(t *testing.T) {
	const subscription = "proxies:\n  - {name: test, type: http, server: example.org, port: 80}\nrules: ['MATCH,DIRECT']\ngeox-url: {geoip: old}"
	for _, profile := range []*store.Profile{nil, {RawContent: subscription}, {RawContent: subscription, UseTemplate: true}} {
		yml, err := GenerateConfig(profile, store.DefaultSettings(), "127.0.0.1:9090")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(yml), "geo-auto-update: false") {
			t.Fatal("native auto updates must stay disabled")
		}
		for key, file := range map[string]string{"geoip": "geoip.dat", "geosite": "geosite.dat", "mmdb": "geoip.metadb", "asn": "GeoLite2-ASN.mmdb"} {
			if !strings.Contains(string(yml), key+": https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/"+file) {
				t.Errorf("missing official source for %s", key)
			}
		}
	}
}

func TestGenerateConfigACL4SSRTemplate(t *testing.T) {
	p := &store.Profile{
		ID:          "test1",
		Name:        "测试节点",
		Type:        "local",
		UseTemplate: true,
		Template:    store.TemplateACL4SSR,
		RawContent:  "vless://11111111-2222-3333-4444-555555555555@hk.example.com:443?security=tls&sni=hk.example.com&type=ws&path=/ws#香港01",
	}
	settings := store.DefaultSettings()
	yml, err := GenerateConfig(p, settings, "127.0.0.1:9090")
	if err != nil {
		t.Fatalf("GenerateConfig failed: %v", err)
	}
	s := string(yml)
	for _, want := range []string{
		"mixed-port: 7890",
		"香港01",
		"🚀 节点选择",
		"♻️ 自动选择",
		"🤖 AI 服务",
		"🐱 GitHub",
		"🛑 全球拦截",
		"GEOSITE,category-ads-all,🛑 全球拦截",
		"GEOSITE,github,🐱 GitHub",
		"GEOSITE,cn,🎯 全球直连",
		"nameserver-policy:",
		"proxy-server-nameserver:",
		"external-controller: 127.0.0.1:9090",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("expected generated YAML to contain %q", want)
		}
	}
	for _, forbidden := range []string{
		"global-client-fingerprint",
		"🇭🇰 香港节点",
		"type: direct",
	} {
		if strings.Contains(s, forbidden) {
			t.Errorf("expected generated YAML NOT to contain %q", forbidden)
		}
	}
}

func TestGenerateConfigRegionalAutoTemplate(t *testing.T) {
	p := &store.Profile{
		ID:          "test2",
		Name:        "多地区节点",
		Type:        "local",
		UseTemplate: true,
		Template:    store.TemplateRegionalAuto,
		RawContent: strings.Join([]string{
			"vless://11111111-2222-3333-4444-555555555555@hk.example.com:443?security=tls#香港01",
			"vless://11111111-2222-3333-4444-555555555555@nz.example.com:443?security=tls#新西兰01",
		}, "\n"),
	}
	settings := store.DefaultSettings()
	yml, err := GenerateConfig(p, settings, "127.0.0.1:9090")
	if err != nil {
		t.Fatalf("GenerateConfig failed: %v", err)
	}
	s := string(yml)
	for _, want := range []string{
		"🇭🇰 香港节点",
		"🌐 其它地区",
		"📋 全部节点",
		"exclude-filter:",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("expected regional YAML to contain %q", want)
		}
	}
	// 新西兰01 must NOT be misclassified into Singapore, and empty regions should be omitted
	for _, forbidden := range []string{
		"🇸🇬 新加坡节点",
		"🇯🇵 日本节点",
		"🇹🇼 台湾节点",
	} {
		if strings.Contains(s, forbidden) {
			t.Errorf("expected regional YAML NOT to contain empty/misclassified group %q", forbidden)
		}
	}
}
