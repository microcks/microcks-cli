/*
 * Copyright The Microcks Authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *  http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package watcher

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/microcks/microcks-cli/pkg/config"
)

// TestTriggerImportSkipsContextWhenClientFails ensures TriggerImport does not
// panic when the Microcks client cannot be created for a context (for example
// an unknown or unresolvable context). Before the fix it dereferenced a nil
// client and crashed the watcher process.
func TestTriggerImportSkipsContextWhenClientFails(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// Write an empty local config so that resolving any context fails and
	// NewClient returns a nil client with an error.
	cfgDir := path.Join(home, ".config", "microcks")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	if err := os.WriteFile(path.Join(cfgDir, "config"), []byte("{}"), 0o600); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	entry := config.WatchEntry{
		FilePath:     path.Join(home, "spec.json"),
		Context:      []string{"missing-context"},
		MainArtifact: true,
	}

	// Should return cleanly instead of panicking on a nil client.
	TriggerImport(entry)
}

func TestTriggerImportUsesSavedConfigAfterRegistryReload(t *testing.T) {
	var selectedUploads, defaultUploads atomic.Int32
	newServer := func(counter *atomic.Int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			counter.Add(1)
			w.WriteHeader(http.StatusCreated)
		}))
	}
	selected := newServer(&selectedUploads)
	defer selected.Close()
	other := newServer(&defaultUploads)
	defer other.Close()
	dir := t.TempDir()
	t.Setenv("MICROCKS_CONFIG_DIR", dir)
	writeWatcherTestConfig(t, filepath.Join(dir, "config"), other.URL)
	selectedConfig := filepath.Join(dir, "selected.yml")
	writeWatcherTestConfig(t, selectedConfig, selected.URL)
	artifact := filepath.Join(dir, "api.yml")
	if err := os.WriteFile(artifact, []byte("artifact"), 0600); err != nil {
		t.Fatal(err)
	}
	watchPath := filepath.Join(dir, "watch")
	if err := config.WriteLocalWatchConfig(config.WatchConfig{Entries: []config.WatchEntry{{
		FilePath: artifact, Context: []string{"team"}, MainArtifact: true, ConfigPath: selectedConfig,
	}}}, watchPath); err != nil {
		t.Fatal(err)
	}
	registry, err := LoadRegistry(watchPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(registry.Entries) != 1 {
		t.Fatalf("registry entries = %d, want 1", len(registry.Entries))
	}
	// A restarted standalone watcher may have a different working directory.
	t.Chdir(t.TempDir())
	TriggerImport(registry.Entries[0])
	if selectedUploads.Load() != 1 || defaultUploads.Load() != 0 {
		t.Fatalf("uploads after reload: selected=%d, default=%d", selectedUploads.Load(), defaultUploads.Load())
	}

	// A missing recorded config must not redirect imports to the default config.
	if err := os.Remove(selectedConfig); err != nil {
		t.Fatal(err)
	}
	TriggerImport(registry.Entries[0])
	if selectedUploads.Load() != 1 || defaultUploads.Load() != 0 {
		t.Fatalf("missing config caused an upload: selected=%d, default=%d", selectedUploads.Load(), defaultUploads.Load())
	}

	// Nor may a URL-shaped context bypass a missing recorded config.
	if err := os.Remove(filepath.Join(dir, "config")); err != nil {
		t.Fatal(err)
	}
	entry := registry.Entries[0]
	entry.Context = []string{other.URL}
	TriggerImport(entry)
	if defaultUploads.Load() != 0 {
		t.Fatal("missing recorded config fell back to a context URL")
	}
}

func TestTriggerImportLegacyEntries(t *testing.T) {
	for _, withConfig := range []bool{true, false} {
		name := "URL without config"
		if withConfig {
			name = "default config"
		}
		t.Run(name, func(t *testing.T) {
			var uploads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				uploads.Add(1)
				w.WriteHeader(http.StatusCreated)
			}))
			defer server.Close()
			dir := t.TempDir()
			t.Setenv("MICROCKS_CONFIG_DIR", dir)
			contextName := server.URL
			if withConfig {
				contextName = "team"
				writeWatcherTestConfig(t, filepath.Join(dir, "config"), server.URL)
			}
			artifact := filepath.Join(dir, "api.yml")
			if err := os.WriteFile(artifact, []byte("artifact"), 0600); err != nil {
				t.Fatal(err)
			}
			TriggerImport(config.WatchEntry{FilePath: artifact, Context: []string{contextName}, MainArtifact: true})
			if uploads.Load() != 1 {
				t.Fatalf("uploads = %d, want 1", uploads.Load())
			}
		})
	}
}

func writeWatcherTestConfig(t *testing.T, path, server string) {
	t.Helper()
	cfg := config.LocalConfig{
		CurrentContext: "team",
		Contexts:       []config.ContextRef{{Name: "team", Server: server, User: "user"}},
		Servers:        []config.Server{{Server: server}},
		Users:          []config.User{{Name: "user"}},
	}
	if err := config.WriteLocalConfig(cfg, path); err != nil {
		t.Fatal(err)
	}
}
