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
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const missingTestArgsMessage = "accepts 3 arg(s), received 2"

func TestTestCommandMissingRunnerWithGlobalFlagsDoesNotPanic(t *testing.T) {
	if os.Getenv("MICROCKS_CLI_TEST_MISSING_RUNNER") == "1" {
		os.Args = []string{
			os.Args[0],
			"test",
			"--microcksURL=http://localhost:8080",
			"--keycloakClientId=foo",
			"--keycloakClientSecret=bar",
			"MyAPI:1.0",
			"http://localhost:3000",
		}

		command, err := NewCommand()
		if err != nil {
			t.Fatal(err)
		}
		if err := command.Execute(); err != nil {
			t.Fatal(err)
		}
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestTestCommandMissingRunnerWithGlobalFlagsDoesNotPanic")
	cmd.Env = append(os.Environ(), "MICROCKS_CLI_TEST_MISSING_RUNNER=1")

	output, err := cmd.CombinedOutput()
	require.Error(t, err)

	exitError, ok := err.(*exec.ExitError)
	require.True(t, ok)
	assert.Equal(t, 1, exitError.ExitCode())
	assert.Contains(t, string(output), missingTestArgsMessage)
	assert.NotContains(t, string(output), "panic:") // core regression guard: must never crash with a stack trace
}

func TestValidateTestEndpoint(t *testing.T) {
	httpSchemes := strings.Join(httpTestEndpointSchemes, ", ")
	asyncSchemes := strings.Join(asyncTestEndpointSchemes, ", ")

	tests := []struct {
		name        string
		endpoint    string
		runner      string
		wantError   bool
		wantSchemes string
	}{
		{name: "http URL", endpoint: "http://example.com/api", runner: "HTTP"},
		{name: "https URL", endpoint: "https://example.com/api", runner: "POSTMAN"},
		{name: "uppercase HTTP scheme", endpoint: "HTTP://example.com/api", runner: "HTTP"},
		{name: "gRPC HTTP URL", endpoint: "http://localhost:9090", runner: "GRPC_PROTOBUF"},
		{name: "kafka async endpoint", endpoint: "kafka://my-cluster-kafka-bootstrap:9092/user-signedup", runner: "ASYNC_API_SCHEMA"},
		{name: "mqtt async endpoint", endpoint: "mqtt://broker:1883/topic", runner: "ASYNC_API_SCHEMA"},
		{name: "ws async endpoint", endpoint: "ws://localhost:8081/ws", runner: "ASYNC_API_SCHEMA"},
		{name: "amqp async endpoint", endpoint: "amqp://broker:5672/my-vhost/t/my-exchange", runner: "ASYNC_API_SCHEMA"},
		{name: "nats async endpoint", endpoint: "nats://broker:4222/user-signedup", runner: "ASYNC_API_SCHEMA"},
		{name: "googlepubsub async endpoint", endpoint: "googlepubsub://my-project/user-signups", runner: "ASYNC_API_SCHEMA"},
		{name: "sqs async endpoint", endpoint: "sqs://eu-west-3/user-signups", runner: "ASYNC_API_SCHEMA"},
		{name: "sns async endpoint", endpoint: "sns://eu-west-3/user-signups", runner: "ASYNC_API_SCHEMA"},
		{name: "ibmmq async endpoint", endpoint: "ibmmq://mqbroker:1414/QM1/queue/DEV.QUEUE.1", runner: "ASYNC_API_SCHEMA"},
		{name: "uppercase async scheme", endpoint: "KAFKA://broker:9092/topic", runner: "ASYNC_API_SCHEMA"},
		{name: "kafka URL with HTTP runner", endpoint: "kafka://broker:9092/topic", runner: "HTTP", wantError: true, wantSchemes: httpSchemes},
		{name: "http URL with async runner", endpoint: "http://example.com/api", runner: "ASYNC_API_SCHEMA", wantError: true, wantSchemes: asyncSchemes},
		{name: "gRPC host and port without scheme", endpoint: "localhost:9090", runner: "GRPC_PROTOBUF", wantError: true, wantSchemes: httpSchemes},
		{name: "file URL with host", endpoint: "file://example.com/etc/passwd", runner: "ASYNC_API_SCHEMA", wantError: true, wantSchemes: asyncSchemes},
		{name: "ftp URL", endpoint: "ftp://example.com/api", runner: "ASYNC_API_SCHEMA", wantError: true, wantSchemes: asyncSchemes},
		{name: "scheme-less host and port", endpoint: "localhost:8080", runner: "HTTP", wantError: true, wantSchemes: httpSchemes},
		{name: "malformed URL", endpoint: "http://[::1", runner: "HTTP", wantError: true, wantSchemes: httpSchemes},
		{name: "missing host", endpoint: "http://", runner: "HTTP", wantError: true, wantSchemes: httpSchemes},
		{name: "missing async host", endpoint: "kafka://", runner: "ASYNC_API_SCHEMA", wantError: true, wantSchemes: asyncSchemes},
		{name: "unsupported runner", endpoint: "http://example.com/api", runner: "UNKNOWN", wantError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateTestEndpoint(tt.endpoint, tt.runner)
			if tt.wantError {
				assert.Equal(t, errors.KindUsage, errors.KindOf(err))
				assert.Error(t, err)
				if tt.wantSchemes != "" {
					assert.Contains(t, err.Error(), tt.wantSchemes)
				}
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestValidateTestEndpointRejectsFileAndSchemeLessForEveryRunner(t *testing.T) {
	for runner := range runnerChoices {
		t.Run(runner+"/file", func(t *testing.T) {
			err := validateTestEndpoint("file:///etc/passwd", runner)
			assert.Equal(t, errors.KindUsage, errors.KindOf(err))
			assert.Error(t, err)
		})
		t.Run(runner+"/scheme-less", func(t *testing.T) {
			err := validateTestEndpoint("localhost:8080", runner)
			assert.Equal(t, errors.KindUsage, errors.KindOf(err))
			assert.Error(t, err)
		})
	}
}
