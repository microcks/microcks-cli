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

package connectors

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/microcks/microcks-cli/pkg/config"
	microckserrors "github.com/microcks/microcks-cli/pkg/errors"
)

func TestUploadArtifact(t *testing.T) {
	t.Run("streams without buffering", testUploadArtifactStreamsWithoutBuffering)
}

func testUploadArtifactStreamsWithoutBuffering(t *testing.T) {
	const fileContent = `{"openapi":"3.0.0","info":{"title":"Test API","version":"1.0.0"}}`
	const expectedResponse = "artifact uploaded"

	// Create a temporary file to simulate an API specification.
	tmpDir := t.TempDir()
	specPath := filepath.Join(tmpDir, "openapi.json")
	if err := os.WriteFile(specPath, []byte(fileContent), 0o600); err != nil {
		t.Fatalf("failed to create temp spec file: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/artifact/upload" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}

		// Verify the multipart form contains the file.
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("failed to get form file: %v", err)
		}
		defer file.Close()

		if header.Filename != "openapi.json" {
			t.Fatalf("unexpected filename: %s", header.Filename)
		}

		body, err := io.ReadAll(file)
		if err != nil {
			t.Fatalf("failed to read uploaded file: %v", err)
		}
		if string(body) != fileContent {
			t.Fatalf("file content mismatch: got %q, want %q", string(body), fileContent)
		}

		// Verify the mainArtifact field.
		if got := r.FormValue("mainArtifact"); got != "true" {
			t.Fatalf("unexpected mainArtifact value: %s", got)
		}

		w.WriteHeader(http.StatusCreated)
		if _, err := w.Write([]byte(expectedResponse)); err != nil {
			t.Fatalf("failed to write response: %v", err)
		}
	}))
	defer server.Close()

	client, err := NewMicrocksClient(server.URL)
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}
	msg, err := client.UploadArtifact(specPath, true)
	if err != nil {
		t.Fatalf("UploadArtifact returned error: %v", err)
	}
	if strings.TrimSpace(msg) != expectedResponse {
		t.Fatalf("expected response %q, got %q", expectedResponse, msg)
	}
}

func TestDownloadArtifactReturnsResponseBody(t *testing.T) {
	const expectedBody = "artifact downloaded"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/artifact/download" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected method: %s", r.Method)
		}
		if err := r.ParseMultipartForm(1024); err != nil {
			t.Fatalf("failed to parse multipart form: %v", err)
		}
		if got := r.FormValue("url"); got != "https://example.com/openapi.yaml" {
			t.Fatalf("unexpected artifact url: %s", got)
		}
		if got := r.FormValue("mainArtifact"); got != "true" {
			t.Fatalf("unexpected mainArtifact value: %s", got)
		}
		w.WriteHeader(http.StatusCreated)
		if _, err := w.Write([]byte(expectedBody)); err != nil {
			t.Fatalf("failed to write response: %v", err)
		}
	}))
	defer server.Close()

	client, err := NewMicrocksClient(server.URL)
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}

	msg, err := client.DownloadArtifact("https://example.com/openapi.yaml", true, "")
	if err != nil {
		t.Fatalf("DownloadArtifact returned error: %v", err)
	}
	if strings.TrimSpace(msg) != expectedBody {
		t.Fatalf("expected response body %q, got %q", expectedBody, msg)
	}
}

func TestGetKeycloakURLRejectsMalformedConfig(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "missing enabled",
			body: `{"auth-server-url":"http://keycloak","realm":"microcks"}`,
			want: "enabled",
		},
		{
			name: "invalid auth server url",
			body: `{"enabled":true,"auth-server-url":42,"realm":"microcks"}`,
			want: "auth-server-url",
		},
		{
			name: "invalid realm",
			body: `{"enabled":true,"auth-server-url":"http://keycloak","realm":42}`,
			want: "realm",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/keycloak/config" {
					t.Fatalf("unexpected path: %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				if _, err := w.Write([]byte(tt.body)); err != nil {
					t.Fatalf("failed to write response: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewMicrocksClient(server.URL)
			if err != nil {
				t.Fatalf("NewMicrocksClient returned error: %v", err)
			}

			_, err = client.GetKeycloakURL()
			if err == nil {
				t.Fatal("GetKeycloakURL returned nil error")
			}
			if got := microckserrors.KindOf(err); got != microckserrors.KindAPI {
				t.Fatalf("KindOf = %v, want %v", got, microckserrors.KindAPI)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not mention %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCreateTestResultClassifiesMalformedResponses(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "invalid json", body: `not-json`, want: "parse test creation response"},
		{name: "missing id", body: `{}`, want: "missing 'id'"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/tests" {
					t.Fatalf("unexpected path: %s", r.URL.Path)
				}
				w.WriteHeader(http.StatusCreated)
				if _, err := w.Write([]byte(tt.body)); err != nil {
					t.Fatalf("failed to write response: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewMicrocksClient(server.URL)
			if err != nil {
				t.Fatalf("NewMicrocksClient returned error: %v", err)
			}

			_, err = client.CreateTestResult("service:1.0", "http://example.test", "OPEN_API_SCHEMA", "", 1000, "", "", "")
			if err == nil {
				t.Fatal("CreateTestResult returned nil error")
			}
			if got := microckserrors.KindOf(err); got != microckserrors.KindAPI {
				t.Fatalf("KindOf = %v, want %v", got, microckserrors.KindAPI)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not mention %q", err.Error(), tt.want)
			}
		})
	}
}

func TestCreateTestResultRejectsInvalidFilteredOperations(t *testing.T) {
	client, err := NewMicrocksClient("http://localhost:8585")
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}

	_, err = client.CreateTestResult("service:1.0", "http://example.test", "OPEN_API_SCHEMA", "", 1000, "{", "", "")
	if err == nil {
		t.Fatal("CreateTestResult returned nil error")
	}
	if got := microckserrors.KindOf(err); got != microckserrors.KindUsage {
		t.Fatalf("KindOf = %v, want %v", got, microckserrors.KindUsage)
	}
}

func TestParseFilteredOperationsRejectsInvalidInputs(t *testing.T) {
	client, err := NewMicrocksClient("http://localhost:8585")
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}

	tests := []struct {
		name  string
		input string
	}{
		{name: "whitespace only", input: "   "},
		{name: "comma only", input: ","},
		{name: "leading comma", input: ",GET /pastries"},
		{name: "trailing comma", input: "GET /pastries,"},
		{name: "empty middle entry", input: "GET /pastries,,POST /pastries"},
		{name: "whitespace middle entry", input: "GET /pastries, ,POST /pastries"},
		{name: "malformed json object", input: "{"},
		{name: "json object", input: `{"operation":"GET /pastries"}`},
		{name: "unclosed json array", input: `["GET /pastries"`},
		{name: "non-string json array", input: `[1, 2]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseFilteredOperations(tt.input)
			if err == nil {
				t.Fatalf("ParseFilteredOperations(%q) returned nil error", tt.input)
			}
			if got := microckserrors.KindOf(err); got != microckserrors.KindUsage {
				t.Fatalf("ParseFilteredOperations(%q) KindOf = %v, want %v", tt.input, got, microckserrors.KindUsage)
			}

			_, err = client.CreateTestResult("service:1.0", "http://example.test", "OPEN_API_SCHEMA", "", 1000, tt.input, "", "")
			if err == nil {
				t.Fatalf("CreateTestResult(%q) returned nil error", tt.input)
			}
			if got := microckserrors.KindOf(err); got != microckserrors.KindUsage {
				t.Fatalf("CreateTestResult(%q) KindOf = %v, want %v", tt.input, got, microckserrors.KindUsage)
			}
		})
	}
}

func TestCreateTestResultSerializesFilteredOperationsAsJSONArray(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantOps  []string
		wantRaw  string
		wantOmit bool
	}{
		{
			name:    "single operation",
			input:   "GET /pastries",
			wantOps: []string{"GET /pastries"},
		},
		{
			name:    "comma-separated without whitespace",
			input:   "GET /pastries,POST /pastries",
			wantOps: []string{"GET /pastries", "POST /pastries"},
		},
		{
			name:    "comma-separated with whitespace",
			input:   " GET /pastries , POST /pastries ",
			wantOps: []string{"GET /pastries", "POST /pastries"},
		},
		{
			name:    "existing json array",
			input:   `["GET /pastries","POST /pastries"]`,
			wantOps: []string{"GET /pastries", "POST /pastries"},
		},
		{
			name:    "json array preserving exact strings",
			input:   `[" GET /pastries ", "POST /items "]`,
			wantOps: []string{" GET /pastries ", "POST /items "},
		},
		{
			name:    "json array preserving comma in operation path",
			input:   `["GET /items/{a,b}", "POST /items"]`,
			wantOps: []string{"GET /items/{a,b}", "POST /items"},
		},
		{
			name:    "empty json array forwarded as-is",
			input:   `[]`,
			wantRaw: `[]`,
		},
		{
			name:    "top-level json null forwarded as-is",
			input:   `null`,
			wantRaw: `null`,
		},
		{
			name:     "omitted when empty",
			input:    "",
			wantOmit: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var capturedBody []byte
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/tests" {
					t.Fatalf("unexpected path: %s", r.URL.Path)
				}
				var err error
				capturedBody, err = io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("failed to read request body: %v", err)
				}
				w.WriteHeader(http.StatusCreated)
				if _, err := w.Write([]byte(`{"id":"test-1"}`)); err != nil {
					t.Fatalf("failed to write response: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewMicrocksClient(server.URL)
			if err != nil {
				t.Fatalf("NewMicrocksClient returned error: %v", err)
			}

			testID, err := client.CreateTestResult("service:1.0", "http://example.test", "OPEN_API_SCHEMA", "", 1000, tt.input, "", "")
			if err != nil {
				t.Fatalf("CreateTestResult returned error: %v", err)
			}
			if testID != "test-1" {
				t.Fatalf("testID = %q, want %q", testID, "test-1")
			}

			var payload map[string]json.RawMessage
			if err := json.Unmarshal(capturedBody, &payload); err != nil {
				t.Fatalf("failed to unmarshal request body: %v", err)
			}

			rawOps, exists := payload["filteredOperations"]
			if tt.wantOmit {
				if exists {
					t.Fatalf("expected filteredOperations to be omitted, got %s", string(rawOps))
				}
				return
			}
			if !exists {
				t.Fatalf("expected filteredOperations in payload %s", string(capturedBody))
			}

			if tt.wantRaw != "" {
				if string(rawOps) != tt.wantRaw {
					t.Fatalf("filteredOperations = %s, want %s", string(rawOps), tt.wantRaw)
				}
				return
			}

			var gotOps []string
			if err := json.Unmarshal(rawOps, &gotOps); err != nil {
				t.Fatalf("filteredOperations %s is not a JSON string array: %v", string(rawOps), err)
			}
			if !slices.Equal(gotOps, tt.wantOps) {
				t.Fatalf("filteredOperations = %v, want %v", gotOps, tt.wantOps)
			}
		})
	}
}

func TestGetFullTestResultChecksStatusBeforeParsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tests/missing" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte("missing test result")); err != nil {
			t.Fatalf("failed to write response: %v", err)
		}
	}))
	defer server.Close()

	client, err := NewMicrocksClient(server.URL)
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}

	_, err = client.GetFullTestResult("missing")
	if err == nil {
		t.Fatal("GetFullTestResult returned nil error")
	}
	if got := microckserrors.KindOf(err); got != microckserrors.KindNotFound {
		t.Fatalf("KindOf = %v, want %v", got, microckserrors.KindNotFound)
	}
	if !strings.Contains(err.Error(), "HTTP 404") {
		t.Fatalf("error %q does not mention HTTP 404", err.Error())
	}
}

func TestListServicesFetchesServicesEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/services" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("page"); got != "1" {
			t.Fatalf("unexpected page: %s", got)
		}
		if got := r.URL.Query().Get("size"); got != "25" {
			t.Fatalf("unexpected size: %s", got)
		}
		if err := json.NewEncoder(w).Encode([]Service{{
			ID:      "svc-1",
			Name:    "Catalog API",
			Version: "1.0.0",
			Type:    "REST",
		}}); err != nil {
			t.Fatalf("failed to encode services response: %v", err)
		}
	}))
	defer server.Close()

	client, err := NewMicrocksClient(server.URL)
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}
	services, err := client.ListServices(1, 25)
	if err != nil {
		t.Fatalf("ListServices returned error: %v", err)
	}
	if len(services) != 1 || services[0].ID != "svc-1" {
		t.Fatalf("unexpected services: %#v", services)
	}
}

func TestGetServiceResolvesNameVersionReference(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/services":
			if err := json.NewEncoder(w).Encode([]Service{{
				ID:      "svc-1",
				Name:    "Catalog API",
				Version: "1.0.0",
				Type:    "REST",
			}}); err != nil {
				t.Fatalf("failed to encode services response: %v", err)
			}
		case "/api/services/svc-1":
			if err := json.NewEncoder(w).Encode(ServiceDetail{
				Service: Service{
					ID:      "svc-1",
					Name:    "Catalog API",
					Version: "1.0.0",
					Type:    "REST",
				},
			}); err != nil {
				t.Fatalf("failed to encode service detail response: %v", err)
			}
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewMicrocksClient(server.URL)
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}
	detail, err := client.GetService("Catalog API:1.0.0")
	if err != nil {
		t.Fatalf("GetService returned error: %v", err)
	}
	if detail.Service.ID != "svc-1" {
		t.Fatalf("unexpected service detail: %#v", detail)
	}
}

func TestGetServiceResolvesNameVersionAcrossPages(t *testing.T) {
	firstPage := make([]Service, serviceLookupPageSize)
	for i := range firstPage {
		firstPage[i] = Service{
			ID:      "filler",
			Name:    "Other API",
			Version: "1.0.0",
			Type:    "REST",
		}
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/services":
			if got := r.URL.Query().Get("size"); got != "100" {
				t.Fatalf("unexpected size: %s", got)
			}
			switch r.URL.Query().Get("page") {
			case "0":
				if err := json.NewEncoder(w).Encode(firstPage); err != nil {
					t.Fatalf("failed to encode first page response: %v", err)
				}
			case "1":
				if err := json.NewEncoder(w).Encode([]Service{{
					ID:      "svc-2",
					Name:    "Catalog API",
					Version: "1.0.0",
					Type:    "REST",
				}}); err != nil {
					t.Fatalf("failed to encode second page response: %v", err)
				}
			default:
				t.Fatalf("unexpected page: %s", r.URL.Query().Get("page"))
			}
		case "/api/services/svc-2":
			if err := json.NewEncoder(w).Encode(ServiceDetail{
				Service: Service{
					ID:      "svc-2",
					Name:    "Catalog API",
					Version: "1.0.0",
					Type:    "REST",
				},
			}); err != nil {
				t.Fatalf("failed to encode service detail response: %v", err)
			}
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client, err := NewMicrocksClient(server.URL)
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}
	detail, err := client.GetService("Catalog API:1.0.0")
	if err != nil {
		t.Fatalf("GetService returned error: %v", err)
	}
	if detail.Service.ID != "svc-2" {
		t.Fatalf("unexpected service detail: %#v", detail)
	}
}

func TestListTestResultsFetchesTestsEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tests" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("serviceId"); got != "svc-1" {
			t.Fatalf("unexpected serviceId: %s", got)
		}
		if err := json.NewEncoder(w).Encode([]TestResultSummary{{
			ID:        "test-1",
			ServiceID: "svc-1",
			Success:   true,
		}}); err != nil {
			t.Fatalf("failed to encode test results response: %v", err)
		}
	}))
	defer server.Close()

	client, err := NewMicrocksClient(server.URL)
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}
	results, err := client.ListTestResults("svc-1", 0, 50)
	if err != nil {
		t.Fatalf("ListTestResults returned error: %v", err)
	}
	if len(results) != 1 || results[0].ID != "test-1" {
		t.Fatalf("unexpected test results: %#v", results)
	}
}

func TestGetFullTestResultClassifiesNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "missing", http.StatusNotFound)
	}))
	defer server.Close()

	client, err := NewMicrocksClient(server.URL)
	if err != nil {
		t.Fatalf("NewMicrocksClient returned error: %v", err)
	}
	_, err = client.GetFullTestResult("missing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if got := microckserrors.KindOf(err); got != microckserrors.KindNotFound {
		t.Fatalf("KindOf = %v, want KindNotFound", got)
	}
}

func createExpiredJWT(t *testing.T, exp time.Time) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(exp),
	})
	tokenString, err := token.SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatalf("failed to sign test JWT: %v", err)
	}
	return tokenString
}

func createDummyJWT(exp int64) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, exp)))
	return header + "." + payload + "."
}

func createJWTWithPayload(payload string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	return header + "." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + "."
}

func TestAccessTokenNeedsRefresh(t *testing.T) {
	now := time.Now().Unix()
	tests := []struct {
		name        string
		token       string
		wantRefresh bool
		wantErr     bool
	}{
		{name: "fresh token", token: createDummyJWT(now + 3600)},
		{name: "near expiry", token: createDummyJWT(now + 5), wantRefresh: true},
		{name: "expiry boundary", token: createDummyJWT(now), wantRefresh: true},
		{name: "expired token", token: createDummyJWT(now - 3600), wantRefresh: true},
		{name: "missing expiry", token: createJWTWithPayload(`{"sub":"user"}`), wantRefresh: true},
		{name: "non numeric expiry", token: createJWTWithPayload(`{"exp":"later"}`), wantErr: true},
		{name: "malformed token", token: "not-a-jwt", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotRefresh, err := accessTokenNeedsRefresh(tt.token)
			if (err != nil) != tt.wantErr {
				t.Fatalf("accessTokenNeedsRefresh error = %v, want error = %t", err, tt.wantErr)
			}
			if gotRefresh != tt.wantRefresh {
				t.Fatalf("accessTokenNeedsRefresh = %t, want %t", gotRefresh, tt.wantRefresh)
			}
		})
	}
}

func TestRefreshAuthToken_ValidTokenNoRefresh(t *testing.T) {
	dummyToken := createDummyJWT(time.Now().Add(time.Hour).Unix())
	localCfg := &config.LocalConfig{
		CurrentContext: "test-context",
		Contexts:       []config.ContextRef{{Name: "test-context", Server: "localhost", User: "test-user"}},
		Servers:        []config.Server{{Name: "localhost", Server: "localhost"}},
		Users:          []config.User{{Name: "test-user", AuthToken: dummyToken, RefreshToken: "some-refresh-token"}},
	}

	client := &microcksClient{ctx: context.Background(), AuthToken: dummyToken, RefreshToken: "some-refresh-token"}
	if err := client.refreshAuthToken(localCfg, "test-context", ""); err != nil {
		t.Fatalf("refreshAuthToken failed: %v", err)
	}
	if client.AuthToken != dummyToken {
		t.Errorf("expected AuthToken to remain %q, got %q", dummyToken, client.AuthToken)
	}
}

func TestRefreshAuthToken_PersistsTokensAgainstContextUser(t *testing.T) {
	expiredToken := createExpiredJWT(t, time.Now().Add(-1*time.Hour))
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	const (
		contextName = "dev-context"
		userName    = "http://localhost:8080"
	)

	var mockServer *httptest.Server
	mockServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/keycloak/config":
			if err := json.NewEncoder(w).Encode(map[string]any{
				"enabled":         true,
				"auth-server-url": mockServer.URL,
				"realm":           "microcks",
			}); err != nil {
				t.Fatalf("failed to encode keycloak config: %v", err)
			}
		case "/realms/microcks/.well-known/openid-configuration":
			if err := json.NewEncoder(w).Encode(map[string]string{
				"authorization_endpoint": mockServer.URL + "/realms/microcks/protocol/openid-connect/auth",
				"token_endpoint":         mockServer.URL + "/realms/microcks/protocol/openid-connect/token",
			}); err != nil {
				t.Fatalf("failed to encode openid config: %v", err)
			}
		case "/realms/microcks/protocol/openid-connect/token":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("failed to parse form: %v", err)
			}
			if got := r.FormValue("grant_type"); got != "refresh_token" {
				t.Errorf("unexpected grant_type: %q", got)
			}
			if got := r.FormValue("refresh_token"); got != "old-refresh-token" {
				t.Errorf("unexpected refresh_token: %q", got)
			}
			if err := json.NewEncoder(w).Encode(map[string]string{
				"access_token":  "new-access-token",
				"refresh_token": "new-refresh-token",
				"token_type":    "Bearer",
			}); err != nil {
				t.Fatalf("failed to encode token response: %v", err)
			}
		default:
			t.Fatalf("unexpected request to: %s", r.URL.Path)
		}
	}))
	defer mockServer.Close()

	initialCfg := &config.LocalConfig{
		CurrentContext: contextName,
		Contexts: []config.ContextRef{
			{Name: contextName, Server: mockServer.URL, User: userName},
		},
		Servers: []config.Server{
			{Server: mockServer.URL},
		},
		Users: []config.User{
			{Name: userName, AuthToken: expiredToken, RefreshToken: "old-refresh-token"},
		},
		Auths: []config.Auth{
			{Server: mockServer.URL, ClientId: "microcks-cli", ClientSecret: "secret"},
		},
	}

	if err := config.WriteLocalConfig(*initialCfg, configPath); err != nil {
		t.Fatalf("failed to write initial config: %v", err)
	}

	apiURL, err := url.Parse(mockServer.URL + "/api/")
	if err != nil {
		t.Fatalf("failed to parse API URL: %v", err)
	}

	client := &microcksClient{
		ctx:          context.Background(),
		APIURL:       apiURL,
		AuthToken:    expiredToken,
		RefreshToken: "old-refresh-token",
		httpClient:   mockServer.Client(),
	}

	err = client.refreshAuthToken(initialCfg, contextName, configPath)
	if err != nil {
		t.Fatalf("refreshAuthToken returned error: %v", err)
	}

	if client.AuthToken != "new-access-token" {
		t.Errorf("expected client AuthToken %q, got %q", "new-access-token", client.AuthToken)
	}
	if client.RefreshToken != "new-refresh-token" {
		t.Errorf("expected client RefreshToken %q, got %q", "new-refresh-token", client.RefreshToken)
	}

	updatedCfg, err := config.ReadLocalConfig(configPath)
	if err != nil {
		t.Fatalf("failed to read updated config: %v", err)
	}

	if len(updatedCfg.Users) != 1 {
		t.Fatalf("expected exactly 1 user in config, got %d: %#v", len(updatedCfg.Users), updatedCfg.Users)
	}

	user, err := updatedCfg.GetUser(userName)
	if err != nil {
		t.Fatalf("failed to get user %q from updated config: %v", userName, err)
	}

	if user.AuthToken != "new-access-token" {
		t.Errorf("expected user AuthToken to be updated to %q, got %q", "new-access-token", user.AuthToken)
	}
	if user.RefreshToken != "new-refresh-token" {
		t.Errorf("expected user RefreshToken to be updated to %q, got %q", "new-refresh-token", user.RefreshToken)
	}

	for _, u := range updatedCfg.Users {
		if u.Name == contextName {
			t.Errorf("unexpected orphan user %q created in config", contextName)
		}
	}
}

func TestRefreshAuthToken_ExpiredRefreshTokenRequiresLogin(t *testing.T) {
	expiredToken := createDummyJWT(time.Now().Add(-time.Hour).Unix())
	localCfg := &config.LocalConfig{
		CurrentContext: "test-context",
		Contexts:       []config.ContextRef{{Name: "test-context", Server: "http://localhost", User: "test-context"}},
		Servers:        []config.Server{{Server: "http://localhost"}},
		Users:          []config.User{{Name: "test-context", AuthToken: expiredToken, RefreshToken: "expired-refresh-token"}},
		Auths:          []config.Auth{{Server: "http://localhost", ClientId: "cli", ClientSecret: "secret"}},
	}

	var mockServer *httptest.Server
	mockServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/keycloak/config":
			if err := json.NewEncoder(w).Encode(map[string]any{
				"enabled": true, "auth-server-url": mockServer.URL, "realm": "microcks",
			}); err != nil {
				t.Errorf("failed to encode Keycloak config: %v", err)
			}
		case "/realms/microcks/.well-known/openid-configuration":
			if err := json.NewEncoder(w).Encode(map[string]string{
				"authorization_endpoint": mockServer.URL + "/realms/microcks/protocol/openid-connect/auth",
				"token_endpoint":         mockServer.URL + "/realms/microcks/protocol/openid-connect/token",
			}); err != nil {
				t.Errorf("failed to encode OIDC configuration: %v", err)
			}
		case "/realms/microcks/protocol/openid-connect/token":
			w.WriteHeader(http.StatusBadRequest)
			if err := json.NewEncoder(w).Encode(map[string]string{
				"error": "invalid_grant", "error_description": "refresh token is not active",
			}); err != nil {
				t.Errorf("failed to encode token error response: %v", err)
			}
		default:
			t.Fatalf("unexpected request to: %s", r.URL.Path)
		}
	}))
	defer mockServer.Close()

	apiURL, err := url.Parse(mockServer.URL + "/api/")
	if err != nil {
		t.Fatalf("failed to parse URL: %v", err)
	}

	client := &microcksClient{
		ctx:          context.Background(),
		APIURL:       apiURL,
		AuthToken:    expiredToken,
		RefreshToken: "expired-refresh-token",
		httpClient:   mockServer.Client(),
	}

	err = client.refreshAuthToken(localCfg, "test-context", filepath.Join(t.TempDir(), "config.yaml"))
	if err == nil {
		t.Fatal("refreshAuthToken returned nil error")
	}
	if got := microckserrors.KindOf(err); got != microckserrors.KindUsage {
		t.Fatalf("KindOf = %v, want %v (error: %v)", got, microckserrors.KindUsage, err)
	}
	if !strings.Contains(err.Error(), "microcks login") {
		t.Fatalf("error %q does not tell the user to log in again", err.Error())
	}
}
