package server

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"testing"
	"time"

	"mihomo-verge/internal/official"
)

func TestCheckSchedule(t *testing.T) {
	start := time.Now()
	first := start.Add(time.Minute)
	second := nextCheck(start, first)
	if second != start.Add(10*time.Minute) {
		t.Fatal(second)
	}
	for i := 0; i < 3; i++ {
		next := nextCheck(start, second)
		if next.Sub(second) != 24*time.Hour {
			t.Fatal(next)
		}
		second = next
	}
}

type releaseStub func(*http.Request) (*http.Response, error)

func (f releaseStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSharedUpdateCache(t *testing.T) {
	var cache releases
	var tags []string
	for i := 12; i >= 1; i-- {
		tag := fmt.Sprintf("v1.2.%d", i)
		name, err := official.CoreName(tag, runtime.GOARCH)
		if err != nil {
			t.Skip(err)
		}
		tags = append(tags, fmt.Sprintf(`{"tag_name":"%s","assets":[{"name":"%s","size":8,"digest":"sha256:%s"}]}`, tag, name, strings.Repeat("a", 64)))
	}
	offline := false
	client := &http.Client{Transport: releaseStub(func(req *http.Request) (*http.Response, error) {
		if offline {
			return nil, fmt.Errorf("offline")
		}
		body := "[" + strings.Join(tags, ",") + "]"
		if strings.HasSuffix(req.URL.Path, "/latest") {
			body = tags[0]
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	list, err := cache.checkCore(context.Background(), client)
	if err != nil || len(list) != 10 || list[0] != "v1.2.12" || list[9] != "v1.2.3" {
		t.Fatal(list, err)
	}
	offline = true
	if _, err = cache.checkCore(context.Background(), client); err == nil {
		t.Fatal("expected failure")
	}
	cached, notice, _ := cache.status("v1.2.1")
	if len(cached) != 10 || notice != "v1.2.12" {
		t.Fatal(cached, notice)
	}
	if _, notice, _ = cache.status("v1.2.12"); notice != "" {
		t.Fatal("stale notice after install", notice)
	}
	offline = false
	tags = tags[1:]
	if _, err = cache.checkCore(context.Background(), client); err != nil {
		t.Fatal(err)
	}
	if _, notice, _ = cache.status("v1.2.1"); notice != "v1.2.11" {
		t.Fatal("manual refresh", notice)
	}
}
