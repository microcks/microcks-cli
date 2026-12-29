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
	"strconv"
	"strings"

	"github.com/microcks/microcks-cli/pkg/config"
	"github.com/microcks/microcks-cli/pkg/connectors"
	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/microcks/microcks-cli/pkg/output"
	"github.com/microcks/microcks-cli/pkg/watcher"
	"github.com/spf13/cobra"
)

func parseImportFileArg(file string) (string, bool) {
	mainArtifact := true
	if separator := strings.LastIndex(file, ":"); separator >= 0 {
		if parsedMainArtifact, err := strconv.ParseBool(file[separator+1:]); err == nil {
			return file[:separator], parsedMainArtifact
		}
	}
	return file, mainArtifact
}

func NewImportCommand(globalClientOpts *connectors.ClientOptions) *cobra.Command {
	var watch bool
	var outputFormat string

	var importCmd = &cobra.Command{
		Use:   "import",
		Short: "import API artifacts on Microcks server",
		Long:  `import API artifacts on Microcks server`,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !output.IsTextOrJSON(outputFormat) {
				return errors.Wrapf(errors.KindUsage, "--output must be one of: text, json")
			}
			if watch && outputFormat == "json" {
				return errors.Wrapf(errors.KindUsage, "--output json is not supported with --watch")
			}
			// Parse subcommand args first.
			if len(args) == 0 {
				return usageErrorf(cmd, "import requires a <specificationFile1[:primary],specificationFile2[:primary]> argument")
			}

			specificationFiles := args[0]

			// Initialize config from command options.
			config.InsecureTLS = globalClientOpts.InsecureTLS
			config.CaCertPaths = globalClientOpts.CaCertPaths
			config.Verbose = globalClientOpts.Verbose

			// Read local config file in case we need some context info.
			localConfig, err := config.ReadLocalConfig(globalClientOpts.ConfigPath)
			if err != nil {
				return errors.Wrap(errors.KindEnvironment, err)
			}

			// Prepare Microcks client.
			var mc connectors.MicrocksClient

			if globalClientOpts.ServerAddr != "" && globalClientOpts.ClientId != "" && globalClientOpts.ClientSecret != "" {
				// Create client with server address.
				var err error
				mc, err = connectors.NewMicrocksClientWithContext(cmd.Context(), globalClientOpts.ServerAddr)
				if err != nil {
					return err
				}

				keycloakURL, err := mc.GetKeycloakURL()
				if err != nil {
					return err
				}

				oauthToken := "unauthenticated-token"
				if keycloakURL != "null" {
					// If Keycloak is enabled, retrieve an OAuth token using Keycloak Client.
					kc, err := connectors.NewKeycloakClientWithContext(cmd.Context(), keycloakURL, globalClientOpts.ClientId, globalClientOpts.ClientSecret)
					if err != nil {
						return err
					}

					oauthToken, err = kc.ConnectAndGetToken()
					if err != nil {
						return err
					}
				}

				// Set Auth token.
				mc.SetOAuthToken(oauthToken)

				// If no context provided use current one from config file or client server address.
				// So that watch config can be updated properly, referencing the right context.
				if globalClientOpts.Context == "" {
					if (localConfig != nil) && (localConfig.CurrentContext != "") {
						globalClientOpts.Context = localConfig.CurrentContext
					} else {
						globalClientOpts.Context = globalClientOpts.ServerAddr
					}
				}

			} else {
				// Create client from config file and using the current or provided context.
				if localConfig == nil {
					return errors.Wrapf(errors.KindUsage, "please login to perform this operation")
				}

				if globalClientOpts.Context == "" {
					globalClientOpts.Context = localConfig.CurrentContext
				}

				mc, err = connectors.NewClient(*globalClientOpts)
				if err != nil {
					return err
				}
			}

			// Handle multiple specification files separated by comma.
			results := importArtifacts(mc, specificationFiles)
			for _, result := range results {
				if result.Error != "" || !watch {
					continue
				}
				f := result.File
				mainArtifact := result.Primary

				// If watch flag is provided, update watch config.
				watchFile, err := config.DefaultLocalWatchPath()
				if err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}

				watchCfg, err := config.ReadLocalWatchConfig(watchFile)
				if err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}
				if watchCfg == nil {
					watchCfg = &config.WatchConfig{}
				}

				// Normalize file path to match the watcher fsnotify events format.
				f = filepath.Clean(f)

				// Upsert entry.
				if err := watchCfg.UpsertEntry(config.WatchEntry{
					FilePath:     f,
					Context:      []string{globalClientOpts.Context},
					MainArtifact: mainArtifact,
				}); err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}

				// Write watch file.
				if err := config.WriteLocalWatchConfig(*watchCfg, watchFile); err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}
			}
			if outputFormat == "text" {
				succeeded := 0
				for _, result := range results {
					if result.Error != "" {
						if _, err := fmt.Printf("Importing '%s'... failed: %s\n", result.File, result.Error); err != nil {
							return errors.Wrap(errors.KindEnvironment, err)
						}
						continue
					}
					succeeded++
					if _, err := fmt.Printf("Importing '%s'... success\n", result.File); err != nil {
						return errors.Wrap(errors.KindEnvironment, err)
					}
				}
				if _, err := fmt.Printf("\nImport completed: %d succeeded, %d failed\n", succeeded, len(results)-succeeded); err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}
			}

			// Start watcher if --watch flag is provided.
			failed := false
			for _, result := range results {
				if result.Error != "" {
					failed = true
					break
				}
			}
			if watch && !failed {
				watchFile, err := config.DefaultLocalWatchPath()
				if err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}

				wm, err := watcher.NewWatchManger(watchFile)
				if err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}

				if _, err := fmt.Println("Watch mode enabled - microcks-watcher started..."); err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}
				wm.RunContext(cmd.Context())
			}
			if outputFormat == "json" {
				if err := output.WriteJSON(os.Stdout, results); err != nil {
					return errors.Wrap(errors.KindEnvironment, err)
				}
			}
			if failed {
				return errors.ErrTestFailed
			}
			return nil
		},
	}

	importCmd.Flags().BoolVar(&watch, "watch", false, "Keep watch on file changes and re-import it on change")
	importCmd.Flags().StringVar(&outputFormat, "output", "text", "Output format: text or json")
	return importCmd
}

type artifactImportResult struct {
	File    string `json:"file"`
	ID      string `json:"id"`
	Primary bool   `json:"primary"`
	Action  string `json:"action"`
	Error   string `json:"error,omitempty"`
}

type artifactUploader interface {
	UploadArtifact(specificationFilePath string, mainArtifact bool) (string, error)
}

func importArtifacts(client artifactUploader, specificationFiles string) []artifactImportResult {
	sepSpecificationFiles := strings.Split(specificationFiles, ",")
	results := make([]artifactImportResult, 0, len(sepSpecificationFiles))
	for _, f := range sepSpecificationFiles {
		f, mainArtifact := parseImportFileArg(f)
		msg, err := client.UploadArtifact(f, mainArtifact)
		if err != nil {
			results = append(results, artifactImportResult{
				File: f, Primary: mainArtifact, Error: err.Error(),
			})
			continue
		}
		action := "discovered"
		if !mainArtifact {
			action = "completed"
		}
		results = append(results, artifactImportResult{
			File: f, ID: msg, Primary: mainArtifact, Action: action,
		})
	}
	return results
}
