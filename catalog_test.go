package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

const catalogFixture = `{
  "rows": [
    {
      "group": "gpu-droplets",
      "id": "gpu-droplets/nvidia-rtx-4000-ada",
      "locations": [{"location": "tor1", "status": "full"}]
    },
    {
      "group": "gpu-droplets",
      "id": "gpu-droplets/nvidia-h100",
      "locations": [
        {"location": "nyc2", "status": "full"},
        {"location": "ams3", "status": "full"},
        {"location": "tor1", "status": "full"}
      ]
    },
    {
      "group": "spot-gpu-droplets",
      "id": "spot-gpu-droplets/nvidia-b300",
      "locations": [{"location": "ric1", "status": "full"}]
    }
  ]
}`

func TestParseGPUCatalogIgnoresCapacityRegions(t *testing.T) {
	catalog, err := ParseGPUCatalog([]byte(catalogFixture))
	if err != nil {
		t.Fatal(err)
	}
	size := Size{
		Slug:    "gpu-4000adax1-20gb",
		Regions: nil,
		GPUInfo: GPUInfo{Model: "nvidia_rtx4000_ada", Count: 1},
	}
	regions, err := catalog.RegionsForSize(size)
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 1 || regions[0] != "tor1" {
		t.Fatalf("regions = %v, want [tor1]", regions)
	}
}

func TestCatalogRegionsUseSlugWhenModelMissing(t *testing.T) {
	catalog, err := ParseGPUCatalog([]byte(catalogFixture))
	if err != nil {
		t.Fatal(err)
	}
	regions, err := catalog.RegionsForSize(Size{Slug: "gpu-h100x8-640gb"})
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 3 || regions[0] != "nyc2" || regions[2] != "tor1" {
		t.Fatalf("regions = %v", regions)
	}
}

func TestFetchGPUCatalog(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(catalogFixture))
	}))
	defer srv.Close()

	catalog, err := fetchGPUCatalog(context.Background(), srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	regions, err := catalog.RegionsForSize(Size{Slug: defaultSize})
	if err != nil {
		t.Fatal(err)
	}
	if PreferRegion(regions, "") != "tor1" {
		t.Fatalf("prefer = %v", regions)
	}
}

func TestCatalogRegionsUnknownSize(t *testing.T) {
	catalog, err := ParseGPUCatalog([]byte(catalogFixture))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.RegionsForSize(Size{Slug: "s-1vcpu-1gb"}); err == nil {
		t.Fatal("expected error for non-GPU size")
	}
}
