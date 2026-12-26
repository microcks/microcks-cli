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
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/microcks/microcks-cli/pkg/connectors"
	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/stretchr/testify/require"
)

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

type mockStartContainerClient struct {
	existsFn func(string) (bool, error)
	createFn func(connectors.ContainerOpts) (string, error)
	startFn  func(string) error

	existsCalls []string
	createCalls int
	startCalls  []string
	closed      bool
}

func (m *mockStartContainerClient) CreateContainer(opts connectors.ContainerOpts) (string, error) {
	m.createCalls++
	if m.createFn != nil {
		return m.createFn(opts)
	}
	return "cid-default", nil
}

func (m *mockStartContainerClient) StartContainer(containerId string) error {
	m.startCalls = append(m.startCalls, containerId)
	if m.startFn != nil {
		return m.startFn(containerId)
	}
	return nil
}

func (m *mockStartContainerClient) StopContainer(containerId string) error {
	return nil
}

func (m *mockStartContainerClient) ContainerExists(containerId string) (bool, error) {
	m.existsCalls = append(m.existsCalls, containerId)
	if m.existsFn != nil {
		return m.existsFn(containerId)
	}
	return false, nil
}

func (m *mockStartContainerClient) CloseClient() error {
	m.closed = true
	return nil
}

func TestStartFailsFastOnContainerNameConflict(t *testing.T) {
	mockClient := &mockStartContainerClient{
		existsFn: func(name string) (bool, error) {
			return true, nil
		},
	}

	origFactory := newContainerClient
	newContainerClient = func(driver string) (connectors.ContainerClient, error) {
		return mockClient, nil
	}
	t.Cleanup(func() { newContainerClient = origFactory })

	cmd := NewStartCommand(&connectors.ClientOptions{
		ConfigPath: filepath.Join(t.TempDir(), "config"),
	})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--no-wait"})

	origStdout := os.Stdout
	devNull, openErr := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, openErr)
	os.Stdout = devNull
	t.Cleanup(func() {
		os.Stdout = origStdout
		_ = devNull.Close()
	})

	err := cmd.Execute()
	require.Error(t, err)
	require.Equal(t, errors.KindEnvironment, errors.KindOf(err))
	require.Contains(t, err.Error(), "microcks")
	require.Contains(t, err.Error(), "--name")
	require.Equal(t, []string{"microcks"}, mockClient.existsCalls)
	require.Zero(t, mockClient.createCalls, "CreateContainer must not be called when container name already exists")
	require.Empty(t, mockClient.startCalls)
	require.True(t, mockClient.closed)
}

func TestStartFailsFastOnContainerExistsError(t *testing.T) {
	mockClient := &mockStartContainerClient{
		existsFn: func(name string) (bool, error) {
			return false, fmt.Errorf("daemon unavailable")
		},
	}

	origFactory := newContainerClient
	newContainerClient = func(driver string) (connectors.ContainerClient, error) {
		return mockClient, nil
	}
	t.Cleanup(func() { newContainerClient = origFactory })

	cmd := NewStartCommand(&connectors.ClientOptions{
		ConfigPath: filepath.Join(t.TempDir(), "config"),
	})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--name", "custom-name", "--no-wait"})

	origStdout := os.Stdout
	devNull, openErr := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, openErr)
	os.Stdout = devNull
	t.Cleanup(func() {
		os.Stdout = origStdout
		_ = devNull.Close()
	})

	err := cmd.Execute()
	require.Error(t, err)
	require.Equal(t, errors.KindEnvironment, errors.KindOf(err))
	require.Contains(t, err.Error(), "daemon unavailable")
	require.Equal(t, []string{"custom-name"}, mockClient.existsCalls)
	require.Zero(t, mockClient.createCalls)
	require.True(t, mockClient.closed)
}

func TestStartProceedsWhenNoContainerNameConflict(t *testing.T) {
	mockClient := &mockStartContainerClient{
		existsFn: func(name string) (bool, error) {
			return false, nil
		},
		createFn: func(opts connectors.ContainerOpts) (string, error) {
			return "cid-123", nil
		},
	}

	origFactory := newContainerClient
	newContainerClient = func(driver string) (connectors.ContainerClient, error) {
		return mockClient, nil
	}
	t.Cleanup(func() { newContainerClient = origFactory })

	cmd := NewStartCommand(&connectors.ClientOptions{
		ConfigPath: filepath.Join(t.TempDir(), "config"),
	})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"--no-wait"})

	origStdout := os.Stdout
	devNull, openErr := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, openErr)
	os.Stdout = devNull
	t.Cleanup(func() {
		os.Stdout = origStdout
		_ = devNull.Close()
	})

	err := cmd.Execute()
	require.NoError(t, err)
	require.Equal(t, []string{"microcks"}, mockClient.existsCalls)
	require.Equal(t, 1, mockClient.createCalls)
	require.Equal(t, []string{"cid-123"}, mockClient.startCalls)
	require.True(t, mockClient.closed)
}
