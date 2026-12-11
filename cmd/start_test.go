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
	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestValidateStartPort(t *testing.T) {
	tests := []struct {
		name    string
		port    string
		wantErr bool
	}{
		{name: "lowest valid port", port: "1"},
		{name: "default port", port: "8585"},
		{name: "highest valid port", port: "65535"},
		{name: "non numeric port", port: "abc", wantErr: true},
		{name: "zero port", port: "0", wantErr: true},
		{name: "negative port", port: "-1", wantErr: true},
		{name: "port above range", port: "65536", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateStartPort(tt.port)
			if tt.wantErr {
				require.EqualError(t, err, "--port must be a number between 1 and 65535, got "+strconv.Quote(tt.port))
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestStartCommandRejectsInvalidPortAsUsageError(t *testing.T) {
	startCmd := NewStartCommand(nil)
	startCmd.SetArgs([]string{"--port", "abc"})

	err := startCmd.Execute()

	require.EqualError(t, err, `--port must be a number between 1 and 65535, got "abc"`)
	require.Equal(t, errors.KindUsage, errors.KindOf(err))
}

func TestWaitForReadyImmediate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/keycloak/config" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	if err := waitForReady(server.URL, 5*time.Second); err != nil {
		t.Errorf("expected ready, got error: %v", err)
	}
}

func TestWaitForReadyAfterRetries(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	if err := waitForReady(server.URL, 10*time.Second); err != nil {
		t.Errorf("expected ready after retries, got error: %v", err)
	}
	if calls.Load() < 3 {
		t.Errorf("expected at least 3 polls, got %d", calls.Load())
	}
}

func TestWaitForReadyTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()

	if err := waitForReady(server.URL, 1*time.Second); err == nil {
		t.Error("expected timeout error, got nil")
	}
}
