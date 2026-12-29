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
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func postmanCollection(name, description string) string {
	return `{"info":{"_postman_id":"5f3c","name":"` + name + `","description":"` + description +
		`","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[]}`
}

func postmanCollectionWithVersion(name, version string) string {
	return `{"info":{"_postman_id":"5f3c","name":"` + name + `","version":` + version +
		`,"schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[]}`
}

func uploadsByPrimaryFlag(t *testing.T, files map[string]string) map[string]bool {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
		require.NoError(t, os.WriteFile(path, []byte(content), 0600))
	}
	client := &orderedImportClient{}

	_, err := ImportDirectory(client, &RealFileSystem{}, dir, ImportConfig{})

	require.NoError(t, err)
	flags := make(map[string]bool, len(client.Uploaded))
	for i, path := range client.Uploaded {
		rel, err := filepath.Rel(dir, path)
		require.NoError(t, err)
		flags[rel] = client.primary[i]
	}
	return flags
}

func TestImportDirectoryPostmanCollections(t *testing.T) {
	tests := []struct {
		name        string
		files       map[string]string
		wantPrimary map[string]bool
	}{
		{
			name: "standalone collection is imported as primary",
			files: map[string]string{
				"petstore.postman_collection.json": postmanCollection("Petstore API", "version=1.0 - Pets"),
			},
			wantPrimary: map[string]bool{"petstore.postman_collection.json": true},
		},
		{
			name: "collection completing an OpenAPI spec in the directory stays secondary",
			files: map[string]string{
				"petstore.yaml": "openapi: 3.0.2\ninfo:\n  title: Petstore API\n  version: '1.0'\n",
				"petstore.json": postmanCollection("Petstore API", "version=1.0 - Pets"),
			},
			wantPrimary: map[string]bool{"petstore.yaml": true, "petstore.json": false},
		},
		{
			name: "collection for another version of a spec in the directory is primary",
			files: map[string]string{
				"petstore.yaml": "openapi: 3.0.2\ninfo:\n  title: Petstore API\n  version: '1.0'\n",
				"petstore.json": postmanCollection("Petstore API", "version=2.0 - Pets"),
			},
			wantPrimary: map[string]bool{"petstore.yaml": true, "petstore.json": true},
		},
		{
			name: "collection for another spec in the directory is primary",
			files: map[string]string{
				"petstore.yaml": "openapi: 3.0.2\ninfo:\n  title: Petstore API\n  version: '1.0'\n",
				"orders.json":   postmanCollection("Orders API", "version=1.0 - Orders"),
			},
			wantPrimary: map[string]bool{"petstore.yaml": true, "orders.json": true},
		},
		{
			name: "collection completing an AsyncAPI spec in the directory stays secondary",
			files: map[string]string{
				"events.yaml": "asyncapi: 2.6.0\ninfo:\n  title: User Events\n  version: '0.1.0'\n",
				"events.json": postmanCollection("User Events", "version=0.1.0 - Events"),
			},
			wantPrimary: map[string]bool{"events.yaml": true, "events.json": false},
		},
		{
			name: "collection with plain info.version completing a spec stays secondary",
			files: map[string]string{
				"petstore.yaml": "openapi: 3.0.2\ninfo:\n  title: Petstore API\n  version: '1.0.0'\n",
				"petstore.json": postmanCollectionWithVersion("Petstore API", `"1.0.0"`),
			},
			wantPrimary: map[string]bool{"petstore.yaml": true, "petstore.json": false},
		},
		{
			name: "collection with structured info.version completing a spec stays secondary",
			files: map[string]string{
				"petstore.yaml": "openapi: 3.0.2\ninfo:\n  title: Petstore API\n  version: '1.0.0'\n",
				"petstore.json": postmanCollectionWithVersion("Petstore API", `{"major":1,"minor":0,"patch":0}`),
			},
			wantPrimary: map[string]bool{"petstore.yaml": true, "petstore.json": false},
		},
		{
			name: "collection with info.version identifier completing a spec stays secondary",
			files: map[string]string{
				"petstore.yaml": "openapi: 3.0.2\ninfo:\n  title: Petstore API\n  version: '1.0.0'\n",
				"petstore.json": postmanCollectionWithVersion("Petstore API", `{"identifier":"1.0.0"}`),
			},
			wantPrimary: map[string]bool{"petstore.yaml": true, "petstore.json": false},
		},
		{
			name: "collection completing a spec with an unquoted numeric version stays secondary",
			files: map[string]string{
				"petstore.yaml": "openapi: 3.0.2\ninfo:\n  title: Petstore API\n  version: 1.0\n",
				"petstore.json": postmanCollection("Petstore API", "version=1.0 - Pets"),
			},
			wantPrimary: map[string]bool{"petstore.yaml": true, "petstore.json": false},
		},
		{
			name: "collection without a version stays secondary",
			files: map[string]string{
				"petstore.json": postmanCollection("Petstore API", "Pets"),
			},
			wantPrimary: map[string]bool{"petstore.json": false},
		},
		{
			name: "collection next to a primary of unknown service stays secondary",
			files: map[string]string{
				"hello.xml":  `<?xml version="1.0"?><con:soapui-project name="HelloService" xmlns:con="http://eviware.com/soapui/config"/>`,
				"hello.json": postmanCollection("HelloService", "version=0.9 - Hello"),
			},
			wantPrimary: map[string]bool{"hello.xml": true, "hello.json": false},
		},
		{
			name: "collection identified only by its Postman schema is primary",
			files: map[string]string{
				"petstore-collection.json": `{"info":{"name":"Petstore API","description":"version=1.0 - Pets",` +
					`"schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[]}`,
			},
			wantPrimary: map[string]bool{"petstore-collection.json": true},
		},
		{
			name: "standalone collection with plain info.version is primary",
			files: map[string]string{
				"petstore.json": postmanCollectionWithVersion("Petstore API", `"1.0.0"`),
			},
			wantPrimary: map[string]bool{"petstore.json": true},
		},
		{
			name: "collection info.version takes precedence over its description",
			files: map[string]string{
				"petstore.yaml": "openapi: 3.0.2\ninfo:\n  title: Petstore API\n  version: '1.0.0'\n",
				"petstore.json": `{"info":{"_postman_id":"5f3c","name":"Petstore API","version":"2.0.0",` +
					`"description":"version=1.0.0 - Pets"},"item":[]}`,
			},
			wantPrimary: map[string]bool{"petstore.yaml": true, "petstore.json": true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantPrimary, uploadsByPrimaryFlag(t, tt.files))
		})
	}
}
