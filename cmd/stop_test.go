/*
 * Copyright The Microcks Authors.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/microcks/microcks-cli/pkg/config"
	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestStopContextSelection(t *testing.T) {
	const (
		alphaServer = "http://localhost:18585"
		betaServer  = "http://localhost:18586"
	)
	tests := []struct {
		name          string
		args          []string
		active        string
		stop          string
		autoRemove    bool
		missingConfig bool
		wantError     errors.Kind
	}{
		{name: "uses the active context by default", active: "alpha", stop: "alpha"},
		{name: "uses the explicit context", args: []string{"--microcks-context=beta"}, active: "alpha", stop: "beta"},
		{name: "works without an active context", args: []string{"--microcks-context=beta"}, stop: "beta"},
		{name: "rejects an unknown context", args: []string{"--microcks-context=unknown"}, active: "alpha", wantError: errors.KindNotFound},
		{name: "rejects an empty selection", args: []string{"--microcks-context="}, active: "alpha", wantError: errors.KindUsage},
		{name: "rejects a selection without a config file", args: []string{"--microcks-context=beta"}, missingConfig: true, wantError: errors.KindNotFound},
		{name: "cleans up only the selected instance", args: []string{"--microcks-context=beta"}, active: "alpha", stop: "beta", autoRemove: true},
		{name: "preserves shared config on cleanup", args: []string{"--microcks-context=beta"}, active: "beta-alias", stop: "beta", autoRemove: true},
		{name: "clears the active selection if it was removed", active: "beta", stop: "beta", autoRemove: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requestMu sync.Mutex
			var requests []string
			docker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestMu.Lock()
				requests = append(requests, r.Method+" "+r.URL.Path)
				requestMu.Unlock()
				switch r.Method {
				case http.MethodGet:
					w.Header().Set("Content-Type", "application/json")
					if _, err := w.Write([]byte(`{"State":{"Running":true}}`)); err != nil {
						t.Errorf("writing Docker response: %v", err)
					}
				case http.MethodPost:
					w.WriteHeader(http.StatusNoContent)
				default:
					w.WriteHeader(http.StatusMethodNotAllowed)
				}
			}))
			defer docker.Close()
			t.Setenv("DOCKER_HOST", "tcp://"+strings.TrimPrefix(docker.URL, "http://"))
			t.Setenv("DOCKER_API_VERSION", "1.43")
			t.Setenv("DOCKER_CERT_PATH", "")
			t.Setenv("DOCKER_TLS_VERIFY", "")

			localConfig := config.LocalConfig{
				CurrentContext: tt.active,
				Contexts: []config.ContextRef{
					{Name: "alpha", Server: alphaServer, User: "alpha", Instance: "alpha"},
					{Name: "beta", Server: betaServer, User: "beta", Instance: "beta"},
				},
				Servers: []config.Server{{Server: alphaServer}, {Server: betaServer}},
				Users:   []config.User{{Name: "alpha"}, {Name: "beta"}},
				Instances: []config.Instance{
					{Name: "alpha", ContainerID: "container-alpha", Driver: "docker", Status: "Running"},
					{Name: "beta", ContainerID: "container-beta", Driver: "docker", Status: "Running", AutoRemove: tt.autoRemove},
				},
				Auths: []config.Auth{{Server: alphaServer}, {Server: betaServer}},
			}
			if tt.active == "beta-alias" {
				localConfig.UpsertContext(config.ContextRef{Name: "beta-alias", Server: betaServer, User: "beta"})
			}
			configPath := filepath.Join(t.TempDir(), "config")
			var originalConfig []byte
			if !tt.missingConfig {
				require.NoError(t, config.WriteLocalConfig(localConfig, configPath))
				var err error
				originalConfig, err = os.ReadFile(configPath)
				require.NoError(t, err)
			}
			cmd, err := NewCommand()
			require.NoError(t, err)
			cmd.SetArgs(append([]string{"stop", "--config", configPath}, tt.args...))
			err = cmd.Execute()
			requestMu.Lock()
			actualRequests := append([]string(nil), requests...)
			requestMu.Unlock()

			if tt.wantError != errors.KindGeneric {
				require.Error(t, err)
				require.Equal(t, tt.wantError, errors.KindOf(err))
				require.Empty(t, actualRequests)
				if tt.missingConfig {
					require.NoFileExists(t, configPath)
				} else {
					currentConfig, err := os.ReadFile(configPath)
					require.NoError(t, err)
					require.Equal(t, originalConfig, currentConfig)
				}
				return
			}
			require.NoError(t, err)
			require.Equal(t, []string{
				"GET /v1.43/containers/container-" + tt.stop + "/json",
				"POST /v1.43/containers/container-" + tt.stop + "/stop",
			}, actualRequests)
			updated, err := config.ReadLocalConfig(configPath)
			require.NoError(t, err)
			require.NotNil(t, updated)
			wantActive := tt.active
			if tt.autoRemove && tt.stop == tt.active {
				wantActive = ""
			}
			require.Equal(t, wantActive, updated.CurrentContext)
			if tt.autoRemove {
				_, err := updated.ResolveContext("beta")
				require.Error(t, err)
				_, err = updated.GetInstance("beta")
				require.Error(t, err)
				_, err = updated.GetAuth(betaServer)
				if tt.active == "beta-alias" {
					require.NoError(t, err)
					_, err = updated.ResolveContext("beta-alias")
					require.NoError(t, err)
				} else {
					require.Error(t, err)
					_, err = updated.GetServer(betaServer)
					require.Error(t, err)
					_, err = updated.GetUser("beta")
					require.Error(t, err)
				}
			} else {
				stopped, err := updated.GetInstance(tt.stop)
				require.NoError(t, err)
				require.Equal(t, "Exited", stopped.Status)
			}
			other := "alpha"
			if tt.stop == "alpha" {
				other = "beta"
			}
			untouched, err := updated.ResolveContext(other)
			require.NoError(t, err)
			require.Equal(t, "Running", untouched.Instance.Status)
		})
	}
}
