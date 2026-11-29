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
package output

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microcks/microcks-cli/pkg/connectors"
)

func sampleResult() *connectors.TestResult {
	return &connectors.TestResult{
		ID:          "abc123",
		Success:     false,
		ElapsedTime: 1500,
		TestCaseResults: []connectors.TestCaseResult{
			{Success: true, OperationName: "GET /products", TestStepResults: []connectors.TestStepResult{
				{Success: true, RequestName: "all"},
			}},
			{Success: false, OperationName: "POST /orders", TestStepResults: []connectors.TestStepResult{
				{Success: false, RequestName: "new", Message: "price: expected number\ngot string"},
			}},
		},
	}
}

func TestNewFormatterAndIsValid(t *testing.T) {
	for _, f := range []string{"text", "json", "yaml", "github-actions", "junit"} {
		if !IsValid(f) {
			t.Errorf("expected %q to be valid", f)
		}
		if _, err := NewFormatter(OutputFormat(f)); err != nil {
			t.Errorf("NewFormatter(%q) errored: %v", f, err)
		}
	}
	if IsValid("xml") {
		t.Error("expected xml to be invalid")
	}
	if _, err := NewFormatter("xml"); err == nil {
		t.Error("expected NewFormatter(xml) to error")
	}
}

func TestJUnitFormatter(t *testing.T) {
	out, err := (&JUnitFormatter{}).Format(sampleResult())
	if err != nil {
		t.Fatal(err)
	}

	var suites junitTestSuites
	if err := xml.Unmarshal([]byte(out), &suites); err != nil {
		t.Fatalf("invalid JUnit XML: %v\n%s", err, out)
	}
	if len(suites.Suites) != 1 {
		t.Fatalf("expected one suite, got %d", len(suites.Suites))
	}
	suite := suites.Suites[0]
	if suite.Name != "abc123" || suite.Tests != 2 || suite.Failures != 1 || suite.Time != 1.5 {
		t.Errorf("unexpected suite: %+v", suite)
	}
	if len(suite.Cases) != 2 {
		t.Fatalf("expected two testcases, got %d", len(suite.Cases))
	}
	if suite.Cases[0].Name != "GET /products" || suite.Cases[0].Failure != nil {
		t.Errorf("unexpected passing testcase: %+v", suite.Cases[0])
	}
	if suite.Cases[1].Failure == nil || suite.Cases[1].Failure.Message != "price: expected number\ngot string" {
		t.Errorf("unexpected failure: %+v", suite.Cases[1].Failure)
	}
}

func TestTextFormatter(t *testing.T) {
	out, err := (&TextFormatter{}).Format(sampleResult())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"FAILURE", "[PASS] GET /products", "[FAIL] POST /orders", "price: expected number"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output missing %q\n%s", want, out)
		}
	}
}

func TestTextFormatter_InProgress(t *testing.T) {
	r := &connectors.TestResult{
		ID:         "test-in-progress",
		InProgress: true,
		Success:    false,
	}
	out, err := (&TextFormatter{}).Format(r)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "IN_PROGRESS") {
		t.Errorf("expected IN_PROGRESS in output, got: %s", out)
	}
}

func TestJSONFormatter(t *testing.T) {
	out, err := (&JSONFormatter{}).Format(sampleResult())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"id": "abc123"`) || !strings.Contains(out, `"operationName": "POST /orders"`) {
		t.Errorf("json output unexpected:\n%s", out)
	}
}

func TestYAMLFormatter(t *testing.T) {
	out, err := (&YAMLFormatter{}).Format(sampleResult())
	if err != nil {
		t.Fatal(err)
	}
	// Keys should be camelCase (json field names), not Go field names.
	if !strings.Contains(out, "id: abc123") || !strings.Contains(out, "testCaseResults:") {
		t.Errorf("yaml output unexpected:\n%s", out)
	}
}

func TestGitHubActionsFormatter(t *testing.T) {
	out, err := (&GitHubActionsFormatter{}).Format(sampleResult())
	if err != nil {
		t.Fatal(err)
	}
	checks := []string{
		"::group::",
		"GET /products",
		"::error title=POST /orders::",
		"price: expected number%0Agot string", // newline escaped in data; colon only escaped in properties
		"::endgroup::",
		"::error title=Microcks contract test::",
	}
	for _, want := range checks {
		if !strings.Contains(out, want) {
			t.Errorf("github-actions output missing %q\n%s", want, out)
		}
	}
	// No ::notice:: for the passing op unless verbose.
	if strings.Contains(out, "::notice title=GET /products::") {
		t.Errorf("unexpected ::notice:: without verbose:\n%s", out)
	}
}

func TestGitHubActionsVerbose(t *testing.T) {
	t.Setenv("MICROCKS_ACTIONS_VERBOSE", "1")
	out, err := (&GitHubActionsFormatter{}).Format(sampleResult())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "::notice title=GET /products::") {
		t.Errorf("expected ::notice:: for passing op in verbose mode:\n%s", out)
	}
}

func TestGitHubActionsStepSummary(t *testing.T) {
	summary := filepath.Join(t.TempDir(), "summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", summary)

	if _, err := (&GitHubActionsFormatter{}).Format(sampleResult()); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(summary)
	if err != nil {
		t.Fatalf("step summary not written: %v", err)
	}
	s := string(data)
	for _, want := range []string{"## Microcks contract test", "| Operation | Result |", "GET /products", "POST /orders"} {
		if !strings.Contains(s, want) {
			t.Errorf("step summary missing %q\n%s", want, s)
		}
	}
}

func TestEscaping(t *testing.T) {
	if got := escapeData("a%b\nc\rd"); got != "a%25b%0Ac%0Dd" {
		t.Errorf("escapeData = %q", got)
	}
	if got := escapeProperty("a:b,c"); got != "a%3Ab%2Cc" {
		t.Errorf("escapeProperty = %q", got)
	}
}

const specFixture = `openapi: 3.0.0
info:
  title: X
  version: 1.0.0
paths:
  /products:
    get:
      operationId: getProducts
      responses:
        "200":
          description: ok
  /orders:
    post:
      operationId: placeOrder
      responses:
        "201":
          description: created
`

func writeSpec(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "spec.yaml")
	if err := os.WriteFile(p, []byte(specFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOperationLine(t *testing.T) {
	spec := writeSpec(t)
	cases := map[string]int{
		"GET /products":    7,  // line of "get:" under /products
		"POST /orders":     13, // line of "post:" under /orders
		"GET /nonexistent": 0,
		"weird":            0, // no method/path split
	}
	for op, want := range cases {
		if got := openAPIOperationLine(spec, op); got != want {
			t.Errorf("openAPIOperationLine(%q) = %d, want %d", op, got, want)
		}
	}
	if got := openAPIOperationLine("/no/such/file.yaml", "GET /products"); got != 0 {
		t.Errorf("missing file = %d, want 0", got)
	}
}

func TestGitHubActionsFileLineAnnotation(t *testing.T) {
	spec := writeSpec(t)
	result := &connectors.TestResult{
		Success: false,
		TestCaseResults: []connectors.TestCaseResult{
			{Success: false, OperationName: "GET /products", TestStepResults: []connectors.TestStepResult{
				{Success: false, RequestName: "r", Message: "boom"},
			}},
		},
	}
	formatter, err := NewFormatter(FormatGitHubActions, WithArtifactPath(spec))
	if err != nil {
		t.Fatal(err)
	}
	out, err := formatter.Format(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"title=GET /products", "file=" + spec, "line=7"} {
		if !strings.Contains(out, want) {
			t.Errorf("annotation missing %q\n%s", want, out)
		}
	}

	// Without an artifact path, no file/line properties.
	plain, err := NewFormatter(FormatGitHubActions)
	if err != nil {
		t.Fatal(err)
	}
	out2, err := plain.Format(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out2, "file=") || strings.Contains(out2, "line=") {
		t.Errorf("did not expect file/line without artifact path:\n%s", out2)
	}
}
