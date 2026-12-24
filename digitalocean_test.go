package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseDropletPublicIP(t *testing.T) {
	raw := []byte(`{
		"droplet": {
			"id": 42,
			"name": "fiction-writer",
			"status": "active",
			"created_at": "2026-12-24T12:00:00Z",
			"size_slug": "gpu-4000adax1-20gb",
			"region": {"slug": "tor1"},
			"networks": {"v4": [
				{"ip_address": "10.0.0.5", "type": "private"},
				{"ip_address": "203.0.113.9", "type": "public"}
			]}
		}
	}`)
	var resp struct {
		Droplet Droplet `json:"droplet"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Droplet.PublicIPv4() != "203.0.113.9" {
		t.Fatalf("ip = %q", resp.Droplet.PublicIPv4())
	}
	if resp.Droplet.CreatedAt.IsZero() {
		t.Fatal("created_at not parsed")
	}
}

func TestParseAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"id":"unauthorized","message":"Unable to authenticate you."}`))
	}))
	defer srv.Close()
	c := NewClient("bad")
	c.baseURL = srv.URL
	_, err := c.ListSizes(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("type %T", err)
	}
	if apiErr.Message != "Unable to authenticate you." {
		t.Fatalf("message %q", apiErr.Message)
	}
}

func TestListGPUDropletsByNameQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("type") != "gpus" {
			t.Errorf("type = %q", r.URL.Query().Get("type"))
		}
		if r.URL.Query().Get("name") != "fiction-writer" {
			t.Errorf("name = %q", r.URL.Query().Get("name"))
		}
		_, _ = w.Write([]byte(`{"droplets":[{"id":1,"name":"fiction-writer","status":"active","networks":{"v4":[]}}]}`))
	}))
	defer srv.Close()
	c := NewClient("tok")
	c.baseURL = srv.URL
	list, err := c.ListGPUDropletsByName(context.Background(), "fiction-writer")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != 1 {
		t.Fatalf("%+v", list)
	}
}

func TestFindSizeAndPreferRegion(t *testing.T) {
	sizes := []Size{{Slug: "gpu-4000adax1-20gb", PriceHourly: 0.76, Regions: []string{"tor1"}}}
	size, ok := FindSize(sizes, "gpu-4000adax1-20gb")
	if !ok || size.PriceHourly != 0.76 {
		t.Fatal("size not found")
	}
	if PreferRegion(size.Regions, "") != "tor1" {
		t.Fatal("expected tor1")
	}
}

func TestParseImage(t *testing.T) {
	if ParseImage("gpu-h100x1-base") != "gpu-h100x1-base" {
		t.Fatal("slug should stay string")
	}
	if ParseImage("12345") != 12345 {
		t.Fatal("snapshot id should be int")
	}
}

func TestRenderUserDataHidesRawPassword(t *testing.T) {
	cfg := DefaultConfig()
	cfg.AdminEmail = "writer@example.com"
	cfg.AdminPassword = "s3cret!"
	out, err := RenderUserData(cfg.UserDataTemplate, cfg, "fiction-writer")
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatal("empty user data")
	}
	if strings.Contains(out, "s3cret!") {
		t.Fatal("raw password should not appear in rendered user data")
	}
	if !strings.Contains(out, "fiction-writer") {
		t.Fatal("volume name missing")
	}
}

func TestParseHeartbeatJSON(t *testing.T) {
	hb, err := ParseHeartbeatJSON([]byte(`{"last_activity": 1710000000.5, "ok": true}`))
	if err != nil {
		t.Fatal(err)
	}
	if !hb.OK || hb.LastActivity < 1710000000 {
		t.Fatalf("%+v", hb)
	}
}

func TestIsNotFound(t *testing.T) {
	if !IsNotFound(&APIError{Status: 404, Message: "not found"}) {
		t.Fatal("expected not found")
	}
	if IsNotFound(&APIError{Status: 401}) {
		t.Fatal("401 is not not-found")
	}
}

func TestCreatedAtRFC3339(t *testing.T) {
	var d Droplet
	if err := json.Unmarshal([]byte(`{"created_at":"2026-12-24T12:00:00Z"}`), &d); err != nil {
		t.Fatal(err)
	}
	if d.CreatedAt.UTC() != time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) {
		t.Fatalf("%v", d.CreatedAt)
	}
}
