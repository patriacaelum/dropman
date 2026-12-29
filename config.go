package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const (
	configFileName     = "config.json"
	defaultDropletName = "fiction-writer"
	defaultSize        = "gpu-4000adax1-20gb"
	defaultImage       = "gpu-h100x1-base"
	defaultVolumeGB    = 100
	defaultIdleMinutes = 60
	heartbeatUser      = "dropman"
	appID              = "com.dropman.app"
)

var volumeNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)

// Config holds local settings. Token and password stay on disk, never logged.
type Config struct {
	APIToken         string `json:"api_token"`
	Region           string `json:"region"`
	DropletName      string `json:"droplet_name"`
	Size             string `json:"size"`
	Image            string `json:"image"`
	SSHFingerprint   string `json:"ssh_fingerprint"`
	VolumeID         string `json:"volume_id"`
	VolumeSizeGB     int    `json:"volume_size_gb"`
	AdminEmail       string `json:"admin_email"`
	AdminPassword    string `json:"admin_password"`
	IdleMinutes      int    `json:"idle_minutes"`
	UserDataTemplate string `json:"user_data_template"`
	LastSelection    string `json:"last_selection"`
}

func DefaultConfig() Config {
	return Config{
		DropletName:      defaultDropletName,
		Size:             defaultSize,
		Image:            defaultImage,
		VolumeSizeGB:     defaultVolumeGB,
		IdleMinutes:      defaultIdleMinutes,
		UserDataTemplate: defaultUserDataTemplate,
	}
}

func (c Config) withDefaults() Config {
	d := DefaultConfig()
	if strings.TrimSpace(c.DropletName) == "" {
		c.DropletName = d.DropletName
	}
	if strings.TrimSpace(c.Size) == "" {
		c.Size = d.Size
	}
	if strings.TrimSpace(c.Image) == "" {
		c.Image = d.Image
	}
	if c.VolumeSizeGB <= 0 {
		c.VolumeSizeGB = d.VolumeSizeGB
	}
	if c.IdleMinutes <= 0 {
		c.IdleMinutes = d.IdleMinutes
	}
	if strings.TrimSpace(c.UserDataTemplate) == "" {
		c.UserDataTemplate = d.UserDataTemplate
	}
	if strings.TrimSpace(c.LastSelection) == "" {
		c.LastSelection = selectionSettings
	}
	return c
}

func ConfigPath(storageDir string) string {
	return filepath.Join(storageDir, configFileName)
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultConfig(), nil
		}
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	return cfg.withDefaults(), nil
}

func SaveConfig(path string, cfg Config) error {
	cfg = cfg.withDefaults()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(path, 0o600)
}

func (c Config) ValidateForAPI() error {
	if strings.TrimSpace(c.APIToken) == "" {
		return errors.New("API token is required")
	}
	if strings.TrimSpace(c.DropletName) == "" {
		return errors.New("droplet name is required")
	}
	return nil
}

func (c Config) ValidateForCreate() error {
	if err := c.ValidateForAPI(); err != nil {
		return err
	}
	if strings.TrimSpace(c.Region) == "" {
		return errors.New("region is required")
	}
	if strings.TrimSpace(c.Size) == "" {
		return errors.New("size slug is required")
	}
	if strings.TrimSpace(c.Image) == "" {
		return errors.New("image is required")
	}
	if strings.TrimSpace(c.AdminEmail) == "" {
		return errors.New("Open WebUI admin email is required")
	}
	if strings.TrimSpace(c.AdminPassword) == "" {
		return errors.New("Open WebUI admin password is required")
	}
	if c.VolumeSizeGB <= 0 {
		return errors.New("volume size must be greater than 0")
	}
	if _, err := VolumeNameFromDroplet(c.DropletName); err != nil && strings.TrimSpace(c.VolumeID) == "" {
		return err
	}
	return nil
}

// VolumeNameFromDroplet maps a droplet name onto DigitalOcean volume naming rules.
func VolumeNameFromDroplet(name string) (string, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || unicode.IsSpace(r):
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	for strings.Contains(out, "--") {
		out = strings.ReplaceAll(out, "--", "-")
	}
	if out == "" || out[0] < 'a' || out[0] > 'z' {
		return "", fmt.Errorf("droplet name %q cannot be used as a volume name", name)
	}
	if len(out) > 64 {
		out = strings.Trim(out[:64], "-")
	}
	if !volumeNamePattern.MatchString(out) {
		return "", fmt.Errorf("volume name %q is invalid", out)
	}
	return out, nil
}

func MaskSecret(s string) string {
	if s == "" {
		return ""
	}
	return "saved"
}
