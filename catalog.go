package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const gpuCatalogURL = "https://docs.digitalocean.com/facts/v1/availability.json"

// GPUCatalog maps DigitalOcean GPU plan IDs to offered datacenter slugs.
type GPUCatalog struct {
	regionsByPlan map[string][]string
}

type catalogFile struct {
	Rows []catalogRow `json:"rows"`
}

type catalogRow struct {
	ID        string            `json:"id"`
	Group     string            `json:"group"`
	Locations []catalogLocation `json:"locations"`
}

type catalogLocation struct {
	Location string `json:"location"`
	Status   string `json:"status"`
}

var gpuPlanByModel = map[string]string{
	"nvidia_rtx4000_ada": "gpu-droplets/nvidia-rtx-4000-ada",
	"nvidia_rtx6000_ada": "gpu-droplets/nvidia-rtx-6000-ada",
	"nvidia_l40s":        "gpu-droplets/nvidia-l40s",
	"nvidia_h100":        "gpu-droplets/nvidia-h100",
	"nvidia_h200":        "gpu-droplets/nvidia-h200",
	"amd_mi300x":         "gpu-droplets/amd-instinct-mi300x",
	"amd_mi325x":         "gpu-droplets/amd-instinct-mi325x",
}

var gpuPlanBySlugPrefix = []struct {
	prefix string
	plan   string
}{
	{"gpu-4000ada", "gpu-droplets/nvidia-rtx-4000-ada"},
	{"gpu-6000ada", "gpu-droplets/nvidia-rtx-6000-ada"},
	{"gpu-l40s", "gpu-droplets/nvidia-l40s"},
	{"gpu-h100", "gpu-droplets/nvidia-h100"},
	{"gpu-h200", "gpu-droplets/nvidia-h200"},
	{"gpu-mi300x", "gpu-droplets/amd-instinct-mi300x"},
	{"gpu-mi325x", "gpu-droplets/amd-instinct-mi325x"},
}

func FetchGPUCatalog(ctx context.Context) (GPUCatalog, error) {
	return fetchGPUCatalog(ctx, gpuCatalogURL, &http.Client{Timeout: 15 * time.Second})
}

func fetchGPUCatalog(ctx context.Context, rawURL string, client *http.Client) (GPUCatalog, error) {
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return GPUCatalog{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return GPUCatalog{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return GPUCatalog{}, err
	}
	if resp.StatusCode >= 300 {
		return GPUCatalog{}, fmt.Errorf("GPU catalog HTTP %d", resp.StatusCode)
	}
	return ParseGPUCatalog(data)
}

func ParseGPUCatalog(data []byte) (GPUCatalog, error) {
	var file catalogFile
	if err := json.Unmarshal(data, &file); err != nil {
		return GPUCatalog{}, fmt.Errorf("parse GPU catalog: %w", err)
	}
	out := GPUCatalog{regionsByPlan: map[string][]string{}}
	for _, row := range file.Rows {
		if row.Group != "gpu-droplets" || row.ID == "" {
			continue
		}
		var regions []string
		seen := map[string]struct{}{}
		for _, loc := range row.Locations {
			slug := strings.TrimSpace(loc.Location)
			if slug == "" {
				continue
			}
			if loc.Status == "future" {
				continue
			}
			if _, ok := seen[slug]; ok {
				continue
			}
			seen[slug] = struct{}{}
			regions = append(regions, slug)
		}
		out.regionsByPlan[row.ID] = regions
	}
	if len(out.regionsByPlan) == 0 {
		return GPUCatalog{}, fmt.Errorf("GPU catalog has no on-demand plans")
	}
	return out, nil
}

func CatalogPlanID(size Size) string {
	if plan, ok := gpuPlanByModel[strings.TrimSpace(size.GPUInfo.Model)]; ok {
		return plan
	}
	slug := strings.TrimSpace(size.Slug)
	for _, row := range gpuPlanBySlugPrefix {
		if strings.HasPrefix(slug, row.prefix) {
			return row.plan
		}
	}
	return ""
}

func (c GPUCatalog) RegionsForSize(size Size) ([]string, error) {
	plan := CatalogPlanID(size)
	if plan == "" {
		return nil, fmt.Errorf("size %q has no GPU catalog plan", size.Slug)
	}
	regions := c.regionsByPlan[plan]
	if len(regions) == 0 {
		return nil, fmt.Errorf("catalog lists no regions for size %q", size.Slug)
	}
	return append([]string(nil), regions...), nil
}

func catalogRegionsForSlug(ctx context.Context, sizes []Size, slug string) ([]string, Size, error) {
	size, ok := FindSize(sizes, slug)
	if !ok {
		return nil, Size{}, fmt.Errorf("size %q not found", slug)
	}
	catalog, err := FetchGPUCatalog(ctx)
	if err != nil {
		return nil, size, err
	}
	regions, err := catalog.RegionsForSize(size)
	return regions, size, err
}
