package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const doAPIBase = "https://api.digitalocean.com/v2"

// Client talks to the DigitalOcean REST API with net/http.
type Client struct {
	token      string
	baseURL    string
	httpClient *http.Client
}

func NewClient(token string) *Client {
	return &Client{
		token:   token,
		baseURL: doAPIBase,
		httpClient: &http.Client{
			Timeout: 45 * time.Second,
		},
	}
}

type APIError struct {
	Status  int
	ID      string `json:"id"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("DigitalOcean API HTTP %d", e.Status)
}

type Size struct {
	Slug        string   `json:"slug"`
	PriceHourly float64  `json:"price_hourly"`
	Regions     []string `json:"regions"`
	Available   bool     `json:"available"`
	Description string   `json:"description"`
	GPUInfo     GPUInfo  `json:"gpu_info"`
}

type GPUInfo struct {
	Model string `json:"model"`
	Count int    `json:"count"`
}

type Volume struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Region     Region `json:"region"`
	DropletIDs []int  `json:"droplet_ids"`
	SizeGB     int    `json:"size_gigabytes"`
}

type Region struct {
	Slug string `json:"slug"`
}

type NetworkV4 struct {
	IPAddress string `json:"ip_address"`
	Type      string `json:"type"`
}

type Droplet struct {
	ID        int       `json:"id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	SizeSlug  string    `json:"size_slug"`
	Region    Region    `json:"region"`
	Networks  struct {
		V4 []NetworkV4 `json:"v4"`
	} `json:"networks"`
	VolumeIDs []string `json:"volume_ids"`
}

func (d Droplet) PublicIPv4() string {
	for _, n := range d.Networks.V4 {
		if n.Type == "public" && n.IPAddress != "" {
			return n.IPAddress
		}
	}
	return ""
}

type listMeta struct {
	Total int `json:"total"`
}

type links struct {
	Pages struct {
		Next string `json:"next"`
	} `json:"pages"`
}

func (c *Client) ListSizes(ctx context.Context) ([]Size, error) {
	var all []Size
	next := c.baseURL + "/sizes?per_page=200"
	for next != "" {
		var page struct {
			Sizes []Size   `json:"sizes"`
			Links links    `json:"links"`
			Meta  listMeta `json:"meta"`
		}
		if err := c.getJSON(ctx, next, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Sizes...)
		next = page.Links.Pages.Next
	}
	return all, nil
}

func FindSize(sizes []Size, slug string) (Size, bool) {
	for _, s := range sizes {
		if s.Slug == slug {
			return s, true
		}
	}
	return Size{}, false
}

func (c *Client) ListGPUDropletsByName(ctx context.Context, name string) ([]Droplet, error) {
	q := url.Values{}
	q.Set("type", "gpus")
	q.Set("name", name)
	q.Set("per_page", "200")
	var page struct {
		Droplets []Droplet `json:"droplets"`
	}
	if err := c.getJSON(ctx, c.baseURL+"/droplets?"+q.Encode(), &page); err != nil {
		return nil, err
	}
	return page.Droplets, nil
}

func (c *Client) GetDroplet(ctx context.Context, id int) (Droplet, error) {
	var resp struct {
		Droplet Droplet `json:"droplet"`
	}
	err := c.getJSON(ctx, fmt.Sprintf("%s/droplets/%d", c.baseURL, id), &resp)
	return resp.Droplet, err
}

type CreateDropletRequest struct {
	Name       string   `json:"name"`
	Region     string   `json:"region"`
	Size       string   `json:"size"`
	Image      any      `json:"image"`
	SSHKeys    []string `json:"ssh_keys,omitempty"`
	Volumes    []string `json:"volumes,omitempty"`
	UserData   string   `json:"user_data,omitempty"`
	Backups    bool     `json:"backups"`
	IPv6       bool     `json:"ipv6"`
	Monitoring bool     `json:"monitoring"`
}

func ParseImage(image string) any {
	image = strings.TrimSpace(image)
	if id, err := strconv.Atoi(image); err == nil {
		return id
	}
	return image
}

func (c *Client) CreateDroplet(ctx context.Context, req CreateDropletRequest) (Droplet, error) {
	var resp struct {
		Droplet Droplet `json:"droplet"`
	}
	if err := c.postJSON(ctx, c.baseURL+"/droplets", req, &resp); err != nil {
		return Droplet{}, err
	}
	return resp.Droplet, nil
}

func (c *Client) DeleteDroplet(ctx context.Context, id int) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("%s/droplets/%d", c.baseURL, id), nil, nil)
}

func (c *Client) GetVolume(ctx context.Context, id string) (Volume, error) {
	var resp struct {
		Volume Volume `json:"volume"`
	}
	err := c.getJSON(ctx, c.baseURL+"/volumes/"+url.PathEscape(id), &resp)
	return resp.Volume, err
}

func (c *Client) ListVolumesByName(ctx context.Context, name, region string) ([]Volume, error) {
	q := url.Values{}
	q.Set("name", name)
	if region != "" {
		q.Set("region", region)
	}
	var resp struct {
		Volumes []Volume `json:"volumes"`
	}
	if err := c.getJSON(ctx, c.baseURL+"/volumes?"+q.Encode(), &resp); err != nil {
		return nil, err
	}
	return resp.Volumes, nil
}

type CreateVolumeRequest struct {
	Name           string `json:"name"`
	Region         string `json:"region"`
	SizeGigabytes  int    `json:"size_gigabytes"`
	FilesystemType string `json:"filesystem_type"`
	Description    string `json:"description,omitempty"`
}

func (c *Client) CreateVolume(ctx context.Context, req CreateVolumeRequest) (Volume, error) {
	var resp struct {
		Volume Volume `json:"volume"`
	}
	if err := c.postJSON(ctx, c.baseURL+"/volumes", req, &resp); err != nil {
		return Volume{}, err
	}
	return resp.Volume, nil
}

func (c *Client) getJSON(ctx context.Context, rawURL string, dest any) error {
	return c.do(ctx, http.MethodGet, rawURL, nil, dest)
}

func (c *Client) postJSON(ctx context.Context, rawURL string, body any, dest any) error {
	return c.do(ctx, http.MethodPost, rawURL, body, dest)
}

func (c *Client) do(ctx context.Context, method, rawURL string, body any, dest any) error {
	var rdr io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		apiErr := &APIError{Status: resp.StatusCode}
		_ = json.Unmarshal(data, apiErr)
		if apiErr.Message == "" {
			apiErr.Message = strings.TrimSpace(string(data))
		}
		if apiErr.Message == "" {
			apiErr.Message = fmt.Sprintf("DigitalOcean API HTTP %d", resp.StatusCode)
		}
		return apiErr
	}
	if dest == nil || len(data) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return fmt.Errorf("decode API response: %w", err)
	}
	return nil
}

func IsNotFound(err error) bool {
	apiErr, ok := err.(*APIError)
	return ok && apiErr.Status == http.StatusNotFound
}
