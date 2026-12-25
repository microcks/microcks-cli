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
	"path/filepath"
	"strings"
	"testing"

	"github.com/microcks/microcks-cli/pkg/config"
	microckserrors "github.com/microcks/microcks-cli/pkg/errors"
)

func TestClientConstructorsRejectBadCACertFile(t *testing.T) {
	oldInsecure := config.InsecureTLS
	oldCaCertPaths := config.CaCertPaths
	t.Cleanup(func() {
		config.InsecureTLS = oldInsecure
		config.CaCertPaths = oldCaCertPaths
	})
	config.InsecureTLS = false
	config.CaCertPaths = filepath.Join(t.TempDir(), "missing-ca.crt")

	constructors := map[string]func() error{
		"NewClient": func() error {
			_, err := NewClient(ClientOptions{ConfigPath: filepath.Join(t.TempDir(), "config")})
			return err
		},
		"NewMicrocksClient": func() error {
			_, err := NewMicrocksClient("http://localhost:8080")
			return err
		},
		"NewKeycloakClient": func() error {
			_, err := NewKeycloakClient("http://localhost:8180/realms/microcks/", "client", "secret")
			return err
		},
	}

	for name, newClient := range constructors {
		t.Run(name, func(t *testing.T) {
			err := newClient()
			if err == nil {
				t.Fatal("expected an error for a missing CA certificate file")
			}
			if kind := microckserrors.KindOf(err); kind != microckserrors.KindUsage {
				t.Fatalf("error kind = %v, want KindUsage", kind)
			}
			if !strings.Contains(err.Error(), "missing-ca.crt") {
				t.Fatalf("error should name the CA file, got: %v", err)
			}
		})
	}
}
