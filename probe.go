package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Heartbeat struct {
	LastActivity float64 `json:"last_activity"`
	OK           bool    `json:"ok"`
}

func dropletHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // self-signed Caddy cert
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func ProbeHTTPSReady(ctx context.Context, ip string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+ip+"/", nil)
	if err != nil {
		return err
	}
	resp, err := dropletHTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 500 {
		return fmt.Errorf("Open WebUI not ready: HTTP %d", resp.StatusCode)
	}
	return nil
}

func FetchHeartbeat(ctx context.Context, ip, password string) (Heartbeat, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+ip+"/dropman/heartbeat", nil)
	if err != nil {
		return Heartbeat{}, err
	}
	req.SetBasicAuth(heartbeatUser, password)
	resp, err := dropletHTTPClient().Do(req)
	if err != nil {
		return Heartbeat{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return Heartbeat{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return Heartbeat{}, fmt.Errorf("heartbeat HTTP %d", resp.StatusCode)
	}
	var hb Heartbeat
	if err := json.Unmarshal(data, &hb); err != nil {
		return Heartbeat{}, fmt.Errorf("parse heartbeat: %w", err)
	}
	return hb, nil
}

func ParseHeartbeatJSON(data []byte) (Heartbeat, error) {
	var hb Heartbeat
	if err := json.Unmarshal(data, &hb); err != nil {
		return Heartbeat{}, err
	}
	return hb, nil
}
