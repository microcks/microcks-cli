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
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigShowOutputsJSONWithoutTokens(t *testing.T) {
	configPath := t.TempDir() + "/config"
	require.NoError(t, os.WriteFile(configPath, []byte(configShowFixture), 0o600))

	out, err := executeCLIForTest(t, "config", "show", "--output", "json", "--config", configPath)
	require.NoError(t, err)

	var result configShowResult
	require.NoError(t, json.Unmarshal([]byte(out), &result))
	assert.Equal(t, "local", result.CurrentContext)
	assert.Equal(t, "http://localhost:8585", result.Server)
	assert.False(t, result.InsecureTLS)
	assert.True(t, result.AuthTokenPresent)
	assert.True(t, result.RefreshTokenPresent)
	assert.Equal(t, "microcks", result.Instance)
	assert.NotContains(t, out, "auth-secret")
	assert.NotContains(t, out, "refresh-secret")
}

func TestConfigShowOutputsTextWithoutTokens(t *testing.T) {
	configPath := t.TempDir() + "/config"
	require.NoError(t, os.WriteFile(configPath, []byte(configShowFixture), 0o600))

	out, err := executeCLIForTest(t, "config", "show", "--config", configPath)
	require.NoError(t, err)

	assert.Contains(t, out, "CURRENT CONTEXT")
	assert.Contains(t, out, "local")
	assert.Contains(t, out, "http://localhost:8585")
	assert.Contains(t, out, "present")
	assert.Contains(t, out, "microcks")
	assert.NotContains(t, out, "auth-secret")
	assert.NotContains(t, out, "refresh-secret")
}

func TestConfigShowUsesMicrocksConfigDir(t *testing.T) {
	configDir := t.TempDir()
	require.NoError(t, os.WriteFile(configDir+"/config", []byte(configShowFixture), 0o600))
	t.Setenv("MICROCKS_CONFIG_DIR", configDir)

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)
	os.Stdout = w
	command, err := NewCommand()
	require.NoError(t, err)
	command.SetArgs([]string{"config", "show", "--output", "json"})
	execErr := command.Execute()
	require.NoError(t, w.Close())
	os.Stdout = oldStdout
	outBytes, err := io.ReadAll(r)
	require.NoError(t, err)
	require.NoError(t, execErr)
	out := string(outBytes)
	assert.Contains(t, out, `"currentContext": "local"`)
}

const configShowFixture = `current-context: local
contexts:
- name: local
  server: http://localhost:8585
  user: local-user
  instance: microcks
servers:
- name: local-server
  server: http://localhost:8585
  insecureTLS: false
users:
- name: local-user
  auth-token: auth-secret
  refresh-token: refresh-secret
instances:
- name: microcks
  image: quay.io/microcks/microcks
  status: running
`
