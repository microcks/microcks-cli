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
	"os"
	"path/filepath"
	"strings"

	"github.com/microcks/microcks-cli/pkg/connectors"
	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// MicrocksClient interface for dependency injection
type MicrocksClient interface {
	UploadArtifact(file string, main bool) (string, error)
}

type FileType struct {
	Extension         string
	IsPrimary         bool
	PostmanCollection bool
	Service           string
}

type ImportResult struct {
	TotalFiles   int
	SuccessCount int
	FailedCount  int
	SuccessFiles []string
	FailedFiles  []string
	Errors       []string
}

type ImportConfig struct {
	Recursive bool
	Pattern   string
	Verbose   bool
}

type FileSystem interface {
	Stat(path string) (os.FileInfo, error)
	Walk(root string, walkFn filepath.WalkFunc) error
	ReadDir(name string) ([]os.DirEntry, error)
	ReadFile(path string) ([]byte, error)
}

type RealFileSystem struct{}

func (fs *RealFileSystem) Stat(path string) (os.FileInfo, error) {
	return os.Stat(path)
}

func (fs *RealFileSystem) Walk(root string, walkFn filepath.WalkFunc) error {
	return filepath.Walk(root, walkFn)
}

func (fs *RealFileSystem) ReadDir(name string) ([]os.DirEntry, error) {
	return os.ReadDir(name)
}

func (fs *RealFileSystem) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}

var supportedExtensions = map[string]bool{
	".yaml": true,
	".yml":  true,
	".json": true,
	".xml":  true,
}

type ImportError struct {
	File string
	Err  error
}

type ValidationError struct {
	Message string
}

func (e ImportError) Error() string {
	return fmt.Sprintf("failed to import %s: %v", e.File, e.Err)
}

func (e ValidationError) Error() string {
	return e.Message
}

func NewImportDirCommand(globalClientOpts *connectors.ClientOptions) *cobra.Command {
	var (
		recursive bool
		pattern   string
		verbose   bool
	)

	var importDirCmd = &cobra.Command{
		Use:   "import-dir",
		Short: "Import API artifacts from a directory",
		Long: `Import API artifacts from a directory recursively.
		
		This command scans a directory for API specification files and imports them into Microcks.
		Supported file types: .yaml, .yml, .json, .xml

		Examples:
			microcks import-dir ./api-specs
			microcks import-dir ./api-specs --recursive
			microcks import-dir ./api-specs --pattern "*.yaml"
			microcks import-dir ./api-specs --recursive --pattern "openapi.*"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return errors.Wrapf(errors.KindUsage, "import-dir requires a directory path argument")
			}

			dirPath := args[0]

			mc, _, err := newCommandClient(globalClientOpts)
			if err != nil {
				return err
			}

			// Set up business logic dependencies
			fs := &RealFileSystem{}
			importConfig := ImportConfig{
				Recursive: recursive,
				Pattern:   pattern,
				Verbose:   verbose,
			}

			// Execute business logic
			result, err := ImportDirectory(mc, fs, dirPath, importConfig)
			if err != nil {
				if _, ok := err.(*ValidationError); ok {
					return errors.Wrap(errors.KindUsage, err)
				}
				return err
			}

			// Display results
			if verbose {
				fmt.Printf("Found %d specification files to import...\n", result.TotalFiles)
				for i, file := range result.SuccessFiles {
					fmt.Printf("[%d/%d] ✓ Imported: %s\n", i+1, result.TotalFiles, file)
				}
				for i, file := range result.FailedFiles {
					errorMsg := "Unknown error"
					if i < len(result.Errors) {
						errorMsg = result.Errors[i]
					}
					fmt.Printf("✗ Failed: %s - %s\n", file, errorMsg)
				}
			} else {
				fmt.Println("\nImport results:")
				for _, file := range result.SuccessFiles {
					fmt.Printf("✓ Imported: %s\n", file)
				}
				for i, file := range result.FailedFiles {
					errorMsg := "Unknown error"
					if i < len(result.Errors) {
						errorMsg = result.Errors[i]
					}
					fmt.Printf("✗ Failed: %s - %s\n", file, errorMsg)
				}
			}

			fmt.Printf("\nImport completed: %d/%d files imported successfully\n", result.SuccessCount, result.TotalFiles)
			return importDirectoryPartialFailure(result)
		},
	}

	importDirCmd.Flags().BoolVar(&recursive, "recursive", false, "Scan subdirectories recursively")
	importDirCmd.Flags().StringVar(&pattern, "pattern", "", "File pattern to match (e.g., '*.yaml', 'openapi.*')")
	importDirCmd.Flags().BoolVar(&verbose, "verbose", false, "Show detailed progress")

	return importDirCmd
}

func importDirectoryPartialFailure(result ImportResult) error {
	if result.FailedCount == 0 {
		return nil
	}
	return errors.Wrapf(errors.KindAPI, "%d/%d files failed to import", result.FailedCount, result.TotalFiles)
}

func ImportDirectory(client MicrocksClient, fs FileSystem, dirPath string, config ImportConfig) (ImportResult, error) {
	if err := validateDirectory(fs, dirPath); err != nil {
		return ImportResult{}, err
	}

	files, err := findSpecificationFiles(fs, dirPath, config.Recursive, config.Pattern)
	if err != nil {
		return ImportResult{}, fmt.Errorf("error scanning directory: %w", err)
	}

	if len(files) == 0 {
		return ImportResult{}, &ValidationError{Message: fmt.Sprintf("no specification files found in directory: %s", dirPath)}
	}

	result := ImportResult{
		TotalFiles:   len(files),
		SuccessFiles: make([]string, 0, len(files)),
		FailedFiles:  make([]string, 0, len(files)),
		Errors:       make([]string, 0, len(files)),
	}

	// Secondary artifacts can only enrich API definitions that already exist.
	fileTypes := classifyFiles(fs, files)
	var primary, secondary []string
	for _, file := range files {
		if fileTypes[file].IsPrimary {
			primary = append(primary, file)
		} else {
			secondary = append(secondary, file)
		}
	}
	orderedFiles := append(primary, secondary...)

	for _, file := range orderedFiles {
		fileType := fileTypes[file]

		msg, err := client.UploadArtifact(file, fileType.IsPrimary)
		if err != nil {
			result.FailedCount++
			result.FailedFiles = append(result.FailedFiles, file)
			result.Errors = append(result.Errors, fmt.Sprintf("error importing %s: %v", file, err))
			continue
		} else {
			action := "discovered"
			if !fileType.IsPrimary {
				action = "completed"
			}
			fmt.Printf("Microcks has %s '%s'\n", action, msg)
		}

		result.SuccessCount++
		result.SuccessFiles = append(result.SuccessFiles, file)
	}

	return result, nil
}

// validateDirectory checks if the directory exists and is accessible
func validateDirectory(fs FileSystem, dirPath string) error {
	info, err := fs.Stat(dirPath)
	if err != nil {
		if os.IsNotExist(err) {
			return &ValidationError{Message: fmt.Sprintf("directory does not exist: %s", dirPath)}
		}
		return fmt.Errorf("error accessing directory %s: %w", dirPath, err)
	}

	if !info.IsDir() {
		return &ValidationError{Message: fmt.Sprintf("path is not a directory: %s", dirPath)}
	}

	return nil
}

func findSpecificationFiles(fs FileSystem, dirPath string, recursive bool, pattern string) ([]string, error) {
	var files []string

	walkFunc := func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() && !recursive && path != dirPath {
			return filepath.SkipDir
		}

		if info.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if !supportedExtensions[ext] {
			return nil
		}

		if pattern != "" {
			matched, err := filepath.Match(pattern, filepath.Base(path))
			if err != nil {
				return err
			}
			if !matched {
				return nil
			}
		}

		files = append(files, path)
		return nil
	}

	err := fs.Walk(dirPath, walkFunc)
	return files, err
}

// classifyFiles detects each file type once, then imports a Postman collection as
// primary when the directory holds no primary artifact for the service it would complete.
func classifyFiles(fs FileSystem, files []string) map[string]FileType {
	fileTypes := make(map[string]FileType, len(files))
	primaryServices := map[string]bool{}
	for _, file := range files {
		fileTypes[file] = detectFileType(fs, file)
		if fileTypes[file].IsPrimary {
			primaryServices[fileTypes[file].Service] = true
		}
	}
	for file, fileType := range fileTypes {
		if completesNoKnownService(fileType, primaryServices) {
			fileType.IsPrimary = true
			fileTypes[file] = fileType
		}
	}
	return fileTypes
}

func completesNoKnownService(fileType FileType, primaryServices map[string]bool) bool {
	unknownPrimary := primaryServices[""]
	return fileType.PostmanCollection && fileType.Service != "" && !unknownPrimary && !primaryServices[fileType.Service]
}

func detectFileType(fs FileSystem, filePath string) FileType {
	fileName := strings.ToLower(filepath.Base(filePath))
	ext := filepath.Ext(filePath)

	content, spec := readContent(fs, filePath)
	if isPrimary, known := detectPrimaryFromContent(content); known {
		return FileType{Extension: ext, IsPrimary: isPrimary, Service: serviceKey(spec.Info.Title, spec.Info.Version)}
	}
	if isPostmanCollection(content) {
		return FileType{Extension: ext, IsPrimary: false, PostmanCollection: true, Service: postmanService(content)}
	}

	// Default to primary for most files
	isPrimary := true

	if strings.Contains(fileName, "postman") || strings.Contains(fileName, "collection") || strings.Contains(fileName, "metadata") || strings.Contains(fileName, "examples") {
		isPrimary = false
	}

	// If there's an OpenAPI file, prefer it as primary
	if strings.Contains(fileName, "openapi") || strings.Contains(fileName, "swagger") {
		isPrimary = true
	}

	return FileType{
		Extension: ext,
		IsPrimary: isPrimary,
	}
}

type specInfo struct {
	Info struct {
		Title   string `yaml:"title"`
		Version string `yaml:"version"`
	} `yaml:"info"`
}

func readContent(fs FileSystem, filePath string) (map[string]interface{}, specInfo) {
	var spec specInfo
	data, err := fs.ReadFile(filePath)
	if err != nil {
		return nil, spec
	}
	var doc map[string]interface{}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, spec
	}
	_ = yaml.Unmarshal(data, &spec)
	return doc, spec
}

func isPostmanCollection(doc map[string]interface{}) bool {
	info, ok := doc["info"].(map[string]interface{})
	if !ok {
		return false
	}
	_, hasID := info["_postman_id"]
	schema, _ := info["schema"].(string)
	return hasID || strings.Contains(schema, "schema.getpostman.com")
}

func serviceKey(name, version string) string {
	return name + ":" + version
}

func postmanService(doc map[string]interface{}) string {
	info, _ := doc["info"].(map[string]interface{})
	name, _ := info["name"].(string)
	version := postmanVersion(info)
	if version == "" {
		return ""
	}
	return serviceKey(name, version)
}

func postmanVersion(info map[string]interface{}) string {
	if version, ok := info["version"]; ok {
		return postmanStructuredVersion(version)
	}
	description, _ := info["description"].(string)
	idx := strings.Index(description, "version=")
	if idx < 0 {
		return ""
	}
	return strings.TrimPrefix(strings.Fields(description[idx:])[0], "version=")
}

func postmanStructuredVersion(version interface{}) string {
	structured, ok := version.(map[string]interface{})
	if !ok {
		return fmt.Sprint(version)
	}
	if identifier, ok := structured["identifier"]; ok {
		return fmt.Sprint(identifier)
	}
	return fmt.Sprintf("%v.%v.%v", structured["major"], structured["minor"], structured["patch"])
}

func detectPrimaryFromContent(doc map[string]interface{}) (isPrimary bool, known bool) {
	for _, key := range []string{"openapi", "swagger", "asyncapi"} {
		if _, ok := doc[key]; ok {
			return true, true
		}
	}
	if apiVersion, ok := doc["apiVersion"].(string); ok && strings.HasPrefix(apiVersion, "mocks.microcks.io/") {
		return false, true
	}
	return false, false
}
