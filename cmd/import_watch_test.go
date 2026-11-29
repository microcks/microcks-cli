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

package cmd

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/microcks/microcks-cli/pkg/config"
)

func TestImportWatchPreservesSelectedConfig(t *testing.T) {
	type upload struct{ server, body string }
	uploads := make(chan upload, 16)
	newServer := func(name string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/artifact/upload" {
				http.NotFound(w, r)
				return
			}
			file, _, err := r.FormFile("file")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			defer file.Close()
			body, err := io.ReadAll(file)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusCreated)
			uploads <- upload{server: name, body: string(body)}
		}))
	}
	selected := newServer("selected")
	defer selected.Close()
	other := newServer("default")
	defer other.Close()

	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("MICROCKS_CONFIG_DIR", dir)
	writeConfig := func(path, server string) {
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
	writeConfig(filepath.Join(dir, "config"), other.URL)
	writeConfig(filepath.Join(dir, "dev.yml"), selected.URL)
	artifact := filepath.Join(dir, "api.yml")
	if err := os.WriteFile(artifact, []byte("initial"), 0600); err != nil {
		t.Fatal(err)
	}

	command, err := NewCommand()
	if err != nil {
		t.Fatal(err)
	}
	command.SetArgs([]string{"--config", "dev.yml", "import", artifact, "--watch"})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- command.ExecuteContext(ctx) }()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("watch command: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("watch command did not stop")
		}
	}()

	select {
	case got := <-uploads:
		if got.server != "selected" || got.body != "initial" {
			t.Fatalf("initial upload = %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("initial upload did not arrive")
	}

	// Retry saves until the watcher is ready, allowing its debounce timer to
	// expire between writes rather than depending on a fixed startup delay.
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(5 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-ticker.C:
			if err := os.WriteFile(artifact, []byte("updated"), 0600); err != nil {
				t.Fatal(err)
			}
		case got := <-uploads:
			if got.server != "selected" || got.body != "updated" {
				t.Fatalf("re-import = %+v, want updated content on selected server", got)
			}
			registry, err := config.ReadLocalWatchConfig(filepath.Join(dir, "watch"))
			if err != nil {
				t.Fatal(err)
			}
			if registry == nil || len(registry.Entries) != 1 {
				t.Fatalf("unexpected watch registry: %+v", registry)
			}
			if got, want := registry.Entries[0].ConfigPath, filepath.Join(dir, "dev.yml"); got != want {
				t.Fatalf("saved config path = %q, want %q", got, want)
			}
			return
		case <-timeout.C:
			t.Fatal("changed file was not re-imported")
		}
	}
}
