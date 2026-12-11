package backend

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/xi0/coderoom-ai/internal/wire"
)

// TestLoadGlobalSubmitHotkey verifies that the submit hotkey defaults to Enter
// when it is missing or unknown, and that configured values survive loading.
func TestLoadGlobalSubmitHotkey(t *testing.T) {
	tests := []struct {
		name    string
		content string // empty means that no global.json is written
		want    string
	}{
		{
			name:    "missing file",
			content: "",
			want:    wire.SubmitHotkeyEnter,
		},
		{
			name:    "missing field",
			content: `{"verbosity": "medium"}`,
			want:    wire.SubmitHotkeyEnter,
		},
		{
			name:    "unknown value",
			content: `{"submit_hotkey": "alt_enter"}`,
			want:    wire.SubmitHotkeyEnter,
		},
		{
			name:    "enter",
			content: `{"submit_hotkey": "enter"}`,
			want:    wire.SubmitHotkeyEnter,
		},
		{
			name:    "ctrl enter",
			content: `{"submit_hotkey": "ctrl_enter"}`,
			want:    wire.SubmitHotkeyCtrlEnter,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			if tt.content != "" {
				fileName := filepath.Join(dir, "global.json")
				if err := os.WriteFile(fileName, []byte(tt.content), 0600); err != nil {
					t.Fatalf("Failed to write global.json: %v", err)
				}
			}

			settings := &Settings{SettingsDir: dir, ProjectDir: dir}
			if err := settings.loadGlobal(); err != nil {
				t.Fatalf("loadGlobal(): %v", err)
			}

			if got := settings.GetSubmitHotkey(); got != tt.want {
				t.Errorf("GetSubmitHotkey() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestDefaultGlobalSettingsPredefinedPrompts verifies that fresh settings
// (missing global.json) are seeded with the three predefined prompts, and that
// POSTed settings keep them when the posted JSON does not mention the field.
func TestDefaultGlobalSettingsPredefinedPrompts(t *testing.T) {
	want := []wire.PredefinedPrompt{
		{
			Title:         "Commit message",
			Prompt:        "Suggest a brief commit message for the changes made in this session.",
			InstantSubmit: true,
		},
		{
			Title:         "Describe project",
			Prompt:        "Describe this project.",
			InstantSubmit: true,
		},
		{
			Title:         "Update README",
			Prompt:        "Update README.md to include",
			InstantSubmit: false,
		},
	}

	t.Run("fresh initialization", func(t *testing.T) {
		dir := t.TempDir()

		settings := &Settings{SettingsDir: dir, ProjectDir: dir}
		if err := settings.loadGlobal(); err != nil {
			t.Fatalf("loadGlobal(): %v", err)
		}

		settings.mu.Lock()
		got := settings.global.PredefinedPrompts
		settings.mu.Unlock()

		if !reflect.DeepEqual(got, want) {
			t.Errorf("predefined prompts = %+v, want %+v", got, want)
		}
	})

	t.Run("post seeds defaults", func(t *testing.T) {
		body := strings.NewReader(`{"verbosity": "high"}`)

		req := httptest.NewRequest(http.MethodPost, "/settings/global", body)
		req.Header.Set("Content-Type", "application/json")

		rec := httptest.NewRecorder()

		settings := &Settings{SettingsDir: t.TempDir(), ProjectDir: t.TempDir()}
		settings.serveGlobal(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("serveGlobal() status = %d, want %d", rec.Code, http.StatusOK)
		}

		settings.mu.Lock()
		got := settings.global.PredefinedPrompts
		verbosity := settings.global.Verbosity
		settings.mu.Unlock()

		if !reflect.DeepEqual(got, want) {
			t.Errorf("predefined prompts = %+v, want %+v", got, want)
		}

		if verbosity != wire.VerbosityHigh {
			t.Errorf("verbosity = %q, want %q", verbosity, wire.VerbosityHigh)
		}
	})
}

// TestGetPredefinedPrompts verifies that the configured predefined prompts are
// returned as a copy, so that callers cannot modify the stored settings, and
// that they are nil when no global settings are loaded.
func TestGetPredefinedPrompts(t *testing.T) {
	dir := t.TempDir()

	settings := &Settings{SettingsDir: dir, ProjectDir: dir}
	if err := settings.loadGlobal(); err != nil {
		t.Fatalf("loadGlobal(): %v", err)
	}

	got := settings.GetPredefinedPrompts()
	if len(got) != 3 {
		t.Fatalf("GetPredefinedPrompts() returned %d prompts, want 3", len(got))
	}

	got[0].Title = "changed"

	if again := settings.GetPredefinedPrompts(); again[0].Title == "changed" {
		t.Error("GetPredefinedPrompts() does not return a copy")
	}
}

// TestGetPredefinedPromptsWithoutGlobalSettings verifies that a Settings value
// without loaded global settings reports no predefined prompts.
func TestGetPredefinedPromptsWithoutGlobalSettings(t *testing.T) {
	settings := &Settings{}

	if got := settings.GetPredefinedPrompts(); got != nil {
		t.Errorf("GetPredefinedPrompts() = %+v, want nil", got)
	}
}

func TestMatchingFiles(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "blockingfiles_test_*")
	if err != nil {
		t.Fatalf("Failed to create temp directory: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	files := []string{
		"Makefile",
		"main.go",
		"main_test.go",
		"internal/ui/ui.go",
		"internal/ui/ui_test.go",
		"internal/backend/settings.go",
		"docs/readme.md",
		".git/config",
	}

	for _, f := range files {
		p := filepath.Join(tmpDir, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatalf("Failed to create directory for %s: %v", f, err)
		}
		if err := os.WriteFile(p, []byte("content"), 0644); err != nil {
			t.Fatalf("Failed to create file %s: %v", f, err)
		}
	}

	settings := &Settings{ProjectDir: tmpDir}

	tests := []struct {
		name    string
		pattern string
		want    []string
	}{
		{
			name:    "matches anywhere",
			pattern: "*_test.go",
			want: []string{
				"internal/ui/ui_test.go",
				"main_test.go",
			},
		},
		{
			name:    "root anchored",
			pattern: "/Makefile",
			want:    []string{"Makefile"},
		},
		{
			name:    "relative path",
			pattern: "internal/ui/*.go",
			want: []string{
				"internal/ui/ui.go",
				"internal/ui/ui_test.go",
			},
		},
		{
			name:    "no matches",
			pattern: "*.rs",
			want:    []string{},
		},
		{
			name:    "git directory skipped",
			pattern: "config",
			want:    []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := settings.matchingFiles(tt.pattern)
			if err != nil {
				t.Fatalf("matchingFiles(%q): %v", tt.pattern, err)
			}
			sort.Strings(got)
			sort.Strings(tt.want)
			if len(got) != len(tt.want) {
				t.Fatalf("matchingFiles(%q) = %v, want %v", tt.pattern, got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("matchingFiles(%q) = %v, want %v", tt.pattern, got, tt.want)
					break
				}
			}
		})
	}
}
