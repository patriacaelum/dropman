package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type CharacterDoc struct {
	Path string
	Text string
}

func BuildExpandMessages(systemPrompt string, chars []CharacterDoc, draft string) []ChatMessage {
	var msgs []ChatMessage
	if strings.TrimSpace(systemPrompt) != "" {
		msgs = append(msgs, ChatMessage{Role: "system", Content: systemPrompt})
	}
	msgs = append(msgs, ChatMessage{Role: "user", Content: BuildExpandUserContent(chars, draft)})
	return msgs
}

func BuildExpandUserContent(chars []CharacterDoc, draft string) string {
	var b strings.Builder
	for _, c := range chars {
		fmt.Fprintf(&b, "----- CHARACTER: %s -----\n%s\n----- END CHARACTER -----\n\n", c.Path, strings.TrimRight(c.Text, "\n"))
	}
	fmt.Fprintf(&b, "----- DRAFT -----\n%s\n----- END DRAFT -----\n\n", strings.TrimRight(draft, "\n"))
	b.WriteString("Expand the draft using the character notes. Return only the expanded prose.")
	return b.String()
}

func ExpandedFilename(draftPath string, now time.Time) string {
	base := filepath.Base(draftPath)
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)
	if name == "" {
		name = "draft"
	}
	return name + "-expanded-" + now.Format("20060102-150405") + ".md"
}

func ExpandedPath(draftPath string, now time.Time) string {
	return filepath.Join(filepath.Dir(draftPath), ExpandedFilename(draftPath, now))
}

func SaveExpansion(draftPath, text string, now time.Time) (string, error) {
	out := ExpandedPath(draftPath, now)
	if filepath.Clean(out) == filepath.Clean(draftPath) {
		return "", fmt.Errorf("refusing to overwrite draft %s", draftPath)
	}
	if _, err := os.Stat(out); err == nil {
		out = uniqueExpandedPath(draftPath, now)
	}
	if err := os.WriteFile(out, []byte(text), 0o644); err != nil {
		return "", err
	}
	return out, nil
}

func uniqueExpandedPath(draftPath string, now time.Time) string {
	dir := filepath.Dir(draftPath)
	base := strings.TrimSuffix(ExpandedFilename(draftPath, now), ".md")
	for i := 2; i < 1000; i++ {
		candidate := filepath.Join(dir, fmt.Sprintf("%s-%d.md", base, i))
		if _, err := os.Stat(candidate); err != nil {
			return candidate
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d.md", base, now.UnixNano()))
}

func ReadCharacterDocs(paths []string) ([]CharacterDoc, error) {
	docs := make([]CharacterDoc, 0, len(paths))
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		docs = append(docs, CharacterDoc{Path: p, Text: string(data)})
	}
	return docs, nil
}

func LoadDraftText(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("draft path is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func ValidateExpandReady(httpsReady bool, ip, email, password, model, draftPath string) error {
	if strings.TrimSpace(ip) == "" || !httpsReady {
		return fmt.Errorf("Open WebUI HTTPS is not ready")
	}
	if strings.TrimSpace(email) == "" {
		return fmt.Errorf("Open WebUI admin email is required")
	}
	if strings.TrimSpace(password) == "" {
		return fmt.Errorf("Open WebUI admin password is required")
	}
	if strings.TrimSpace(model) == "" {
		return fmt.Errorf("select a model before Expand")
	}
	if strings.TrimSpace(draftPath) == "" {
		return fmt.Errorf("choose a draft Markdown file")
	}
	return nil
}

func MissingModelError(model string) error {
	return fmt.Errorf("model %q is not available on Open WebUI", model)
}
