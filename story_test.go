package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in, err := NewStory("Night Road", "NR")
	if err != nil {
		t.Fatal(err)
	}
	in.SystemPrompt = "Write vividly."
	in.CharacterFiles = []string{`C:\vault\mara.md`}
	in.CharacterFolder = `C:\vault\chars`
	in.Model = "llama3.2"
	in.Temperature = 0.7
	in.LastDraftPath = `C:\vault\draft.md`
	in.LastExpansion = "Once upon a time."
	path := StoryPath(dir, in.ID)
	if err := SaveStory(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadStory(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != in.ID || out.Name != in.Name || out.Icon != in.Icon {
		t.Fatalf("identity mismatch: %+v", out)
	}
	if out.SystemPrompt != in.SystemPrompt || out.Model != in.Model || out.Temperature != in.Temperature {
		t.Fatalf("settings mismatch: %+v", out)
	}
	if out.LastDraftPath != in.LastDraftPath || out.LastExpansion != in.LastExpansion {
		t.Fatalf("last-use mismatch: %+v", out)
	}
	if len(out.CharacterFiles) != 1 || out.CharacterFiles[0] != in.CharacterFiles[0] {
		t.Fatalf("characters mismatch: %+v", out.CharacterFiles)
	}
}

func TestLoadStoryDefaultsTemperature(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plain.json")
	if err := os.WriteFile(path, []byte(`{"id":"plain","name":"Plain"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := LoadStory(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Temperature != defaultTemperature {
		t.Fatalf("temperature = %v", s.Temperature)
	}
}

func TestListAndDeleteStories(t *testing.T) {
	dir := t.TempDir()
	a, err := NewStory("Alpha", "")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	b, err := NewStory("Beta", "B")
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveStory(StoryPath(dir, a.ID), a); err != nil {
		t.Fatal(err)
	}
	if err := SaveStory(StoryPath(dir, b.ID), b); err != nil {
		t.Fatal(err)
	}
	list, err := ListStories(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %d stories", len(list))
	}
	if err := DeleteStory(dir, a.ID); err != nil {
		t.Fatal(err)
	}
	list, err = ListStories(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != b.ID {
		t.Fatalf("after delete: %+v", list)
	}
}

func TestBubbleLabel(t *testing.T) {
	if got := BubbleLabel(Story{Name: "Night Road", Icon: "🌙"}); got != "🌙" {
		t.Fatalf("icon label = %q", got)
	}
	if got := BubbleLabel(Story{Name: "Night Road"}); got != "Ni" {
		t.Fatalf("letters label = %q", got)
	}
	if got := BubbleLabel(Story{Name: "Q"}); got != "Q" {
		t.Fatalf("short label = %q", got)
	}
}

func TestCollectCharacterPathsDedupesFolderMarkdown(t *testing.T) {
	dir := t.TempDir()
	linked := filepath.Join(dir, "mara.md")
	other := filepath.Join(dir, "notes.md")
	skip := filepath.Join(dir, "skip.txt")
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(sub, "ivo.md")
	for _, p := range []string{linked, other, skip, nested} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := Story{
		CharacterFiles:  []string{linked},
		CharacterFolder: dir,
	}
	got, err := CollectCharacterPaths(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %v", got)
	}
	if got[0] != linked {
		t.Fatalf("linked file should stay first: %v", got)
	}
}

func TestMissingCharacterLinksAndRemove(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "here.md")
	if err := os.WriteFile(present, []byte("here"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "gone.md")
	s := Story{CharacterFiles: []string{present, missing}}
	got := MissingCharacterLinks(s)
	if len(got) != 1 || got[0] != missing {
		t.Fatalf("missing = %v", got)
	}
	RemoveCharacterLinks(&s, got)
	if len(s.CharacterFiles) != 1 || s.CharacterFiles[0] != present {
		t.Fatalf("after remove: %v", s.CharacterFiles)
	}
}

func TestNormalizeSelection(t *testing.T) {
	stories := []Story{{ID: "abc", Name: "A"}}
	if got := NormalizeSelection("", stories); got != selectionSettings {
		t.Fatalf("empty = %q", got)
	}
	if got := NormalizeSelection("abc", stories); got != "abc" {
		t.Fatalf("story = %q", got)
	}
	if got := NormalizeSelection("missing", stories); got != selectionSettings {
		t.Fatalf("missing story = %q", got)
	}
}

func TestConfigLastSelectionRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	in := DefaultConfig()
	in.LastSelection = "story-1"
	if err := SaveConfig(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.LastSelection != "story-1" {
		t.Fatalf("last selection = %q", out.LastSelection)
	}
}
