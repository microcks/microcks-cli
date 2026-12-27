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
	"strings"

	"github.com/microcks/microcks-cli/pkg/connectors"
)

// JUnitFormatter renders one JUnit testcase for each tested operation.
type JUnitFormatter struct{}

type junitTestSuites struct {
	XMLName xml.Name         `xml:"testsuites"`
	Suites  []junitTestSuite `xml:"testsuite"`
}

type junitTestSuite struct {
	Name     string          `xml:"name,attr"`
	Tests    int             `xml:"tests,attr"`
	Failures int             `xml:"failures,attr"`
	Time     float64         `xml:"time,attr"`
	Cases    []junitTestCase `xml:"testcase"`
}

type junitTestCase struct {
	Name    string        `xml:"name,attr"`
	Time    float64       `xml:"time,attr"`
	Failure *junitFailure `xml:"failure,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr,omitempty"`
	Text    string `xml:",chardata"`
}

func (f *JUnitFormatter) Format(r *connectors.TestResult) (string, error) {
	suite := junitTestSuite{
		Name:  r.ID,
		Tests: len(r.TestCaseResults),
		Time:  millisecondsToSeconds(r.ElapsedTime),
	}

	for _, result := range r.TestCaseResults {
		caseResult := junitTestCase{
			Name: result.OperationName,
			Time: millisecondsToSeconds(result.ElapsedTime),
		}
		if !result.Success {
			suite.Failures++
			message := junitFailureMessage(result)
			caseResult.Failure = &junitFailure{Message: message, Text: message}
		}
		suite.Cases = append(suite.Cases, caseResult)
	}

	data, err := xml.MarshalIndent(junitTestSuites{Suites: []junitTestSuite{suite}}, "", "  ")
	if err != nil {
		return "", err
	}
	return xml.Header + string(data), nil
}

func junitFailureMessage(result connectors.TestCaseResult) string {
	var messages []string
	for _, step := range result.TestStepResults {
		if !step.Success && strings.TrimSpace(step.Message) != "" {
			messages = append(messages, step.Message)
		}
	}
	if len(messages) == 0 {
		return result.OperationName + " did not conform to the contract"
	}
	return strings.Join(messages, "\n")
}

func millisecondsToSeconds(milliseconds int32) float64 {
	return float64(milliseconds) / 1000
}
