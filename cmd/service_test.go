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
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microcks/microcks-cli/pkg/config"
)

func TestServiceListCommandOutputsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/services" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if err := json.NewEncoder(w).Encode([]map[string]string{{
			"id":      "svc-1",
			"name":    "Catalog API",
			"version": "1.0.0",
			"type":    "REST",
		}}); err != nil {
			t.Fatalf("failed to encode services response: %v", err)
		}
	}))
	defer server.Close()

	out, err := executeCLIForTest(t, "service", "list", "--microcksURL", server.URL, "--output", "json")
	if err != nil {
		t.Fatalf("command returned error: %v", err)
	}
	if !strings.Contains(out, `"id": "svc-1"`) {
		t.Fatalf("unexpected output: %s", out)
	}
}

func TestServiceGetCommandOutputsJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/services/svc-1" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{
			"service": map[string]string{
				"id":      "svc-1",
				"name":    "Catalog API",
				"version": "1.0.0",
				"type":    "REST",
			},
		}); err != nil {
			t.Fatalf("failed to encode service response: %v", err)
		}
	}))
	defer server.Close()

	out, err := executeCLIForTest(t, "service", "get", "svc-1", "--microcksURL", server.URL, "--output", "json")
	if err != nil {
		t.Fatalf("command returned error: %v", err)
	}
	if !strings.Contains(out, `"name": "Catalog API"`) {
		t.Fatalf("unexpected output: %s", out)
	}
}

func executeCLIForTest(t *testing.T, args ...string) (string, error) {
	t.Helper()

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe returned error: %v", err)
	}
	os.Stdout = w

	command, err := NewCommand()
	if err != nil {
		t.Fatalf("NewCommand returned error: %v", err)
	}
	if !slices.Contains(args, "--config") {
		args = append(args, "--config", t.TempDir()+"/config.yaml")
	}
	command.SetArgs(args)

	execErr := command.Execute()
	if err := w.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}
	os.Stdout = oldStdout

	out, readErr := io.ReadAll(r)
	if readErr != nil {
		t.Fatalf("ReadAll returned error: %v", readErr)
	}
	return string(out), execErr
}

func TestCommandsFailFastOnBadCACertFile(t *testing.T) {
	missingCA := filepath.Join(t.TempDir(), "missing-ca.crt")
	t.Cleanup(func() { config.CaCertPaths = "" })

	tests := []struct {
		name string
		args []string
	}{
		{name: "service list json", args: []string{"service", "list", "--output", "json"}},
		{name: "test yaml", args: []string{"test", "Catalog API:1.0.0", "http://localhost:8080", "HTTP", "--output", "yaml"}},
		{name: "test github-actions", args: []string{"test", "Catalog API:1.0.0", "http://localhost:8080", "HTTP", "--output", "github-actions"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer server.Close()

			args := append(tc.args, "--microcksURL", server.URL, "--caCerts", missingCA)
			out, err := executeCLIForTest(t, args...)

			if err == nil {
				t.Fatal("expected an error for a missing --caCerts file")
			}
			if !strings.Contains(err.Error(), "missing-ca.crt") {
				t.Fatalf("error should name the CA file, got: %v", err)
			}
			if got := ExitCodeFor(err); got != 2 {
				t.Fatalf("exit code = %d, want 2 (usage)", got)
			}
			if out != "" {
				t.Fatalf("stdout must stay empty, got: %q", out)
			}
			if n := requests.Load(); n != 0 {
				t.Fatalf("no request should reach the server, got %d", n)
			}
		})
	}
}
