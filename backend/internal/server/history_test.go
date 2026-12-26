package server

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHistoryWindow(t *testing.T) {
	s := new(Server)
	h := &s.history
	now := time.Now().Unix()
	for i := int64(0); i < 8000; i++ {
		h.record(now-7999+i, traffic{Up: i})
	}
	h.record(now, traffic{Up: 9000})
	if h.size != 3600 || h.points[h.head].At != now-3599 {
		t.Fatal(h.size, h.head)
	}
	w := httptest.NewRecorder()
	s.handleHistory(w, httptest.NewRequest("GET", "/api/system/history", nil))
	var result struct{ Points []point }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Points[len(result.Points)-1].Up != 9000 {
		t.Fatal(err)
	}
	h.expire(now + 3600)
	if h.size != 0 {
		t.Fatal("expired samples retained")
	}
	if !newer("v1.19.10", "v1.19.9") || newer("v1.19.9", "v1.19.10") || newer("v1.0.0-alpha", "v0.9.0") || !newer("1.6.0", "v1.5.0") || newer("1.5.0", "v1.5.0") {
		t.Fatal("version order")
	}
	if asn, isp := parseASOrg("AS13335 Cloudflare, Inc."); asn != 13335 || isp != "Cloudflare, Inc." {
		t.Fatal("parseASOrg:", asn, isp)
	}
	if asn, isp := parseASOrg("Unknown ISP"); asn != 0 || isp != "Unknown ISP" {
		t.Fatal("parseASOrg fallback:", asn, isp)
	}
}
