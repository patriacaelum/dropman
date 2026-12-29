package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	storiesDirName     = "stories"
	defaultTemperature = 0.8
	selectionSettings  = "settings"
)

// Story is one fiction workspace. Vault Markdown stays on disk, not in this JSON.
type Story struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Icon            string    `json:"icon"`
	SystemPrompt    string    `json:"system_prompt"`
	CharacterFiles  []string  `json:"character_files"`
	CharacterFolder string    `json:"character_folder"`
	Model           string    `json:"model"`
	Temperature     float64   `json:"temperature"`
	LastDraftPath   string    `json:"last_draft_path"`
	LastExpansion   string    `json:"last_expansion"`
	CreatedAt       time.Time `json:"created_at"`
}

func StoriesDir(storageDir string) string {
	return filepath.Join(storageDir, storiesDirName)
}

func StoryPath(storageDir, id string) string {
	return filepath.Join(StoriesDir(storageDir), id+".json")
}

func NewStoryID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return time.Now().UTC().Format("20060102150405") + "-" + hex.EncodeToString(b[:]), nil
}

func NewStory(name, icon string) (Story, error) {
	id, err := NewStoryID()
	if err != nil {
		return Story{}, err
	}
	return Story{
		ID:             id,
		Name:           strings.TrimSpace(name),
		Icon:           strings.TrimSpace(icon),
		CharacterFiles: []string{},
		Temperature:    defaultTemperature,
		CreatedAt:      time.Now().UTC(),
	}, nil
}

func (s Story) withDefaults() Story {
	if s.CharacterFiles == nil {
		s.CharacterFiles = []string{}
	}
	if s.Temperature < 0 {
		s.Temperature = defaultTemperature
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	return s
}

func validStoryID(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
		return false
	}
	return true
}

func LoadStory(path string) (Story, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Story{}, err
	}
	var s Story
	if err := json.Unmarshal(data, &s); err != nil {
		return Story{}, fmt.Errorf("parse story: %w", err)
	}
	if strings.TrimSpace(s.ID) == "" {
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		s.ID = base
	}
	raw := map[string]json.RawMessage{}
	_ = json.Unmarshal(data, &raw)
	if _, ok := raw["temperature"]; !ok {
		s.Temperature = defaultTemperature
	}
	return s.withDefaults(), nil
}

func SaveStory(path string, s Story) error {
	s = s.withDefaults()
	if !validStoryID(s.ID) {
		return fmt.Errorf("invalid story id %q", s.ID)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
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

func ListStories(storageDir string) ([]Story, error) {
	dir := StoriesDir(storageDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Story{}, nil
		}
		return nil, err
	}
	out := make([]Story, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		s, err := LoadStory(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].Name < out[j].Name
		}
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func DeleteStory(storageDir, id string) error {
	if !validStoryID(id) {
		return fmt.Errorf("invalid story id %q", id)
	}
	err := os.Remove(StoryPath(storageDir, id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func FindStory(stories []Story, id string) (Story, int) {
	for i, s := range stories {
		if s.ID == id {
			return s, i
		}
	}
	return Story{}, -1
}

func BubbleLabel(s Story) string {
	icon := strings.TrimSpace(s.Icon)
	if icon != "" {
		return icon
	}
	name := strings.TrimSpace(s.Name)
	runes := []rune(name)
	if len(runes) == 0 {
		return "?"
	}
	if len(runes) == 1 {
		return string(runes)
	}
	return string(runes[:2])
}

func pathKey(path string) string {
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

func isMarkdown(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".md")
}

// ListMarkdownInFolder returns every .md file under dir, including subfolders.
func ListMarkdownInFolder(dir string) ([]string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("character folder is not a directory: %s", dir)
	}
	var out []string
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if isMarkdown(d.Name()) {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// CollectCharacterPaths returns linked files first, then folder .md files, deduplicated.
func CollectCharacterPaths(s Story) ([]string, error) {
	seen := map[string]struct{}{}
	var out []string
	add := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		key := pathKey(path)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		out = append(out, path)
	}
	for _, p := range s.CharacterFiles {
		add(p)
	}
	if strings.TrimSpace(s.CharacterFolder) != "" {
		files, err := ListMarkdownInFolder(s.CharacterFolder)
		if err != nil {
			return nil, err
		}
		for _, p := range files {
			add(p)
		}
	}
	return out, nil
}

func MissingFiles(paths []string) []string {
	var missing []string
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			missing = append(missing, p)
		}
	}
	return missing
}

// MissingCharacterLinks reports linked character files that are gone.
// Folder-scanned files are omitted because a fresh scan only lists existing files.
func MissingCharacterLinks(s Story) []string {
	return MissingFiles(s.CharacterFiles)
}

func RemoveCharacterLinks(s *Story, paths []string) {
	drop := map[string]struct{}{}
	for _, p := range paths {
		drop[pathKey(p)] = struct{}{}
	}
	kept := make([]string, 0, len(s.CharacterFiles))
	for _, p := range s.CharacterFiles {
		if _, ok := drop[pathKey(p)]; ok {
			continue
		}
		kept = append(kept, p)
	}
	s.CharacterFiles = kept
}

func AddCharacterLink(s *Story, path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	key := pathKey(path)
	for _, existing := range s.CharacterFiles {
		if pathKey(existing) == key {
			return
		}
	}
	s.CharacterFiles = append(s.CharacterFiles, path)
}

func NormalizeSelection(sel string, stories []Story) string {
	sel = strings.TrimSpace(sel)
	if sel == "" || sel == selectionSettings {
		return selectionSettings
	}
	if _, i := FindStory(stories, sel); i >= 0 {
		return sel
	}
	return selectionSettings
}
