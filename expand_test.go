package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildExpandMessages(t *testing.T) {
	msgs := BuildExpandMessages("Stay in scene.", []CharacterDoc{
		{Path: "mara.md", Text: "Mara is a cartographer."},
	}, "Mara walked.")
	if len(msgs) != 2 {
		t.Fatalf("got %d messages", len(msgs))
	}
	if msgs[0].Role != "system" || msgs[0].Content != "Stay in scene." {
		t.Fatalf("system = %+v", msgs[0])
	}
	user := msgs[1].Content
	for _, want := range []string{
		"----- CHARACTER: mara.md -----",
		"Mara is a cartographer.",
		"----- DRAFT -----",
		"Mara walked.",
		"Return only the expanded prose.",
	} {
		if !strings.Contains(user, want) {
			t.Fatalf("prompt missing %q in %q", want, user)
		}
	}
}

func TestBuildExpandMessagesOmitsEmptySystem(t *testing.T) {
	msgs := BuildExpandMessages("  ", nil, "Draft.")
	if len(msgs) != 1 || msgs[0].Role != "user" {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestExpandedFilename(t *testing.T) {
	now := time.Date(2026, 12, 28, 16, 47, 5, 0, time.Local)
	got := ExpandedFilename(filepath.Join("vault", "chapter-one.md"), now)
	if got != "chapter-one-expanded-20261228-164705.md" {
		t.Fatalf("filename = %q", got)
	}
	path := ExpandedPath(filepath.Join("vault", "chapter-one.md"), now)
	if filepath.Base(path) != got {
		t.Fatalf("path = %q", path)
	}
	if filepath.Dir(path) != "vault" && filepath.Base(filepath.Dir(path)) != "vault" {
		t.Fatalf("expanded file should sit beside the draft: %q", path)
	}
}

func TestSaveExpansionDoesNotOverwriteDraft(t *testing.T) {
	dir := t.TempDir()
	draft := filepath.Join(dir, "scene.md")
	if err := os.WriteFile(draft, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 28, 9, 8, 7, 0, time.Local)
	out, err := SaveExpansion(draft, "expanded text", now)
	if err != nil {
		t.Fatal(err)
	}
	if out == draft {
		t.Fatal("expansion overwrote the draft")
	}
	orig, err := os.ReadFile(draft)
	if err != nil {
		t.Fatal(err)
	}
	if string(orig) != "original" {
		t.Fatalf("draft changed: %q", orig)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "expanded text" {
		t.Fatalf("expansion = %q", got)
	}
}

func TestParseChatStream(t *testing.T) {
	raw := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"Hello"}}]}`,
		`data: {"choices":[{"delta":{"content":" world"}}]}`,
		`data: [DONE]`,
		"",
	}, "\n")
	var got []string
	text, err := ParseChatStream(strings.NewReader(raw), func(delta string) {
		got = append(got, delta)
	})
	if err != nil {
		t.Fatal(err)
	}
	if text != "Hello world" {
		t.Fatalf("text = %q", text)
	}
	if strings.Join(got, "") != "Hello world" {
		t.Fatalf("deltas = %v", got)
	}
}

func TestParseOpenWebUIModels(t *testing.T) {
	ids, err := ParseOpenWebUIModels([]byte(`{"data":[{"id":"llama3.2"},{"id":"mistral"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != "llama3.2" || ids[1] != "mistral" {
		t.Fatalf("ids = %v", ids)
	}
	if ModelPresent(ids, "llama3.2") == false || ModelPresent(ids, "missing") {
		t.Fatal("model presence check failed")
	}
}

func TestValidateExpandReady(t *testing.T) {
	if err := ValidateExpandReady(false, "1.2.3.4", "a@b.c", "pw", "m", "draft.md"); err == nil {
		t.Fatal("expected HTTPS requirement")
	}
	if err := ValidateExpandReady(true, "1.2.3.4", "a@b.c", "pw", "m", "draft.md"); err != nil {
		t.Fatal(err)
	}
}

func TestMissingModelError(t *testing.T) {
	err := MissingModelError("ghost-model")
	if err == nil || !strings.Contains(err.Error(), "ghost-model") {
		t.Fatalf("error = %v", err)
	}
}
