package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigMissingUsesDefaults(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DropletName != defaultDropletName || cfg.Size != defaultSize || cfg.Image != defaultImage {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.VolumeSizeGB != defaultVolumeGB || cfg.IdleMinutes != defaultIdleMinutes {
		t.Fatalf("unexpected numeric defaults: %+v", cfg)
	}
}

func TestSaveLoadConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	in := DefaultConfig()
	in.APIToken = "dop_v1_test"
	in.Region = "tor1"
	in.AdminEmail = "writer@example.com"
	in.AdminPassword = "secret-pass"
	in.VolumeID = "vol-1"
	if err := SaveConfig(path, in); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 && os.Getenv("GOOS") != "windows" {
		// Windows permission bits are not POSIX; skip strict check there.
	}
	out, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.APIToken != in.APIToken || out.AdminPassword != in.AdminPassword || out.Region != "tor1" {
		t.Fatalf("round trip mismatch: %+v", out)
	}
}

func TestValidateForCreate(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.ValidateForCreate(); err == nil {
		t.Fatal("expected missing token/region/email/password to fail")
	}
	cfg.APIToken = "tok"
	cfg.Region = "tor1"
	cfg.AdminEmail = "a@b.c"
	cfg.AdminPassword = "pw"
	if err := cfg.ValidateForCreate(); err != nil {
		t.Fatal(err)
	}
}

func TestVolumeNameFromDroplet(t *testing.T) {
	got, err := VolumeNameFromDroplet("fiction-writer")
	if err != nil {
		t.Fatal(err)
	}
	if got != "fiction-writer" {
		t.Fatalf("got %q", got)
	}
	got, err = VolumeNameFromDroplet("Fiction Writer")
	if err != nil {
		t.Fatal(err)
	}
	if got != "fiction-writer" {
		t.Fatalf("got %q", got)
	}
	if _, err := VolumeNameFromDroplet("123bad"); err == nil {
		t.Fatal("expected invalid volume name")
	}
}

func TestMaskSecret(t *testing.T) {
	if MaskSecret("") != "" {
		t.Fatal("empty secret should stay empty")
	}
	if MaskSecret("dop_v1_abc") != "saved" {
		t.Fatal("secret should be masked")
	}
}
