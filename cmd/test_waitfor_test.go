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
	"testing"

	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseWaitForValid(t *testing.T) {
	tests := []struct {
		value string
		want  int64
	}{
		{value: "500milli", want: 500},
		{value: "05sec", want: 5000},
		{value: "08sec", want: 8000},
		{value: "09sec", want: 9000},
		{value: "30sec", want: 30000},
		{value: "5min", want: 300000},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			got, err := parseWaitFor(tt.value)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseWaitForRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"-15sec", "0sec", "0milli", "0min", "-500milli", "10days", "sec", ""} {
		t.Run(value, func(t *testing.T) {
			_, err := parseWaitFor(value)
			require.Error(t, err)
			assert.Equal(t, errors.KindUsage, errors.KindOf(err))
		})
	}
}
