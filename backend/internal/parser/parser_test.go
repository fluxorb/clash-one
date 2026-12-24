package parser

import (
	"encoding/base64"
	"testing"
)

func TestParseVLESSReality(t *testing.T) {
	for _, flag := range []string{"true", "false", "1"} {
		p, err := ParseSingleURI("vless://test@example.org:443?type=tcp&security=reality&pbk=abc&sid=abcd&support-x25519mlkem768=" + flag)
		if err != nil || p["network"] != "tcp" || p["reality-opts"].(map[string]any)["support-x25519mlkem768"] != (flag != "false") {
			t.Fatalf("REALITY flag %s: %v, %v", flag, p, err)
		}
	}
	uri := "vless://11111111-2222-3333-4444-555555555555@example.com:443?encryption=none&flow=xtls-rprx-vision&security=reality&sni=www.microsoft.com&fp=chrome&pbk=pubKey123&sid=abcd&type=tcp#%E9%A6%99%E6%B8%AF-Reality"
	res, err := ParseContent(uri, "[主]")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Format != "uri-list" || len(res.Proxies) != 1 {
		t.Fatalf("expected 1 proxy uri-list, got format=%s len=%d", res.Format, len(res.Proxies))
	}
	p := res.Proxies[0]
	if p["name"] != "[主]香港-Reality" {
		t.Errorf("unexpected name: %v", p["name"])
	}
	if p["type"] != "vless" || p["flow"] != "xtls-rprx-vision" || p["servername"] != "www.microsoft.com" {
		t.Errorf("unexpected vless fields: %#v", p)
	}
	ro, ok := p["reality-opts"].(map[string]any)
	if !ok || ro["public-key"] != "pubKey123" || ro["short-id"] != "abcd" {
		t.Errorf("unexpected reality-opts: %#v", p["reality-opts"])
	}
}

func TestParseVMessAndBase64(t *testing.T) {
	vmessPayload := `{"v":"2","ps":"日本-01","add":"jp.example.com","port":"443","id":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee","aid":"0","scy":"auto","net":"ws","type":"none","host":"jp.example.com","path":"/ws","tls":"tls","sni":"jp.example.com"}`
	vmessURI := "vmess://" + base64.StdEncoding.EncodeToString([]byte(vmessPayload))
	ssURI := "ss://" + base64.RawURLEncoding.EncodeToString([]byte("aes-256-gcm:secretpass")) + "@sg.example.com:8388#%E6%96%B0%E5%8A%A0%E5%9D%A1-SS"
	hy2URI := "hysteria2://myPass@us.example.com:443?sni=us.example.com&insecure=1#%E7%BE%8E%E5%9B%BD-HY2"

	sub := base64.StdEncoding.EncodeToString([]byte(vmessURI + "\n" + ssURI + "\n" + hy2URI))
	res, err := ParseContent(sub, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Format != "base64" || len(res.Proxies) != 3 {
		t.Fatalf("expected base64 with 3 proxies, got format=%s len=%d", res.Format, len(res.Proxies))
	}
	if res.Proxies[0]["type"] != "vmess" || res.Proxies[0]["name"] != "日本-01" {
		t.Errorf("unexpected vmess: %#v", res.Proxies[0])
	}
	if res.Proxies[1]["type"] != "ss" || res.Proxies[1]["cipher"] != "aes-256-gcm" {
		t.Errorf("unexpected ss: %#v", res.Proxies[1])
	}
	if res.Proxies[2]["type"] != "hysteria2" || res.Proxies[2]["password"] != "myPass" {
		t.Errorf("unexpected hy2: %#v", res.Proxies[2])
	}
}

func TestParseClashYAML(t *testing.T) {
	raw := `
proxies:
  - name: "香港节点"
    type: trojan
    server: hk.example.com
    port: 443
    password: pass
`
	res, err := ParseContent(raw, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Format != "clash-yaml" || len(res.Proxies) != 1 {
		t.Fatalf("expected clash-yaml with 1 proxy, got %s %d", res.Format, len(res.Proxies))
	}
}
