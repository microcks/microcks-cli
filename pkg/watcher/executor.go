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

package watcher

import (
	"context"
	"fmt"
	"os"

	"github.com/microcks/microcks-cli/pkg/config"
	"github.com/microcks/microcks-cli/pkg/connectors"
)

func TriggerImport(entry config.WatchEntry) {
	TriggerImportWithContext(context.Background(), entry)
}

func TriggerImportWithContext(ctx context.Context, entry config.WatchEntry) {
	// Older watch entries without a saved path use the default configuration.
	cfgPath := entry.ConfigPath
	var err error
	if cfgPath == "" {
		cfgPath, err = config.DefaultLocalConfigPath()
		if err != nil {
			fmt.Printf("[ERROR] Error while loading config: %s\n", err.Error())
			return
		}
	}
	_, statErr := os.Stat(cfgPath)
	if statErr != nil && (entry.ConfigPath != "" || !os.IsNotExist(statErr)) {
		fmt.Printf("[ERROR] Cannot read config %q: %v\n", cfgPath, statErr)
		return
	}

	fmt.Println("[INFO] Re-importing changed file: " + entry.FilePath)

	for _, context := range entry.Context {

		// Prepare Microcks client.
		var mc connectors.MicrocksClient

		// If config path exist, instantiate client with it.
		if statErr == nil {
			globalClientOpts := &connectors.ClientOptions{
				RequestContext: ctx,
				ConfigPath:     cfgPath,
				Context:        context,
			}

			mc, err = connectors.NewClient(*globalClientOpts)
			if err != nil {
				fmt.Printf("[ERROR] Cannot connect to Microcks client: %v in context '%s'\n", err, context)
				continue
			}
		} else {
			// We have no config file, so just create a client with context as server URL.
			var cerr error
			mc, cerr = connectors.NewMicrocksClientWithContext(ctx, context)
			if cerr != nil {
				fmt.Printf("[ERROR] Cannot create Microcks client for context '%s': %v\n", context, cerr)
				continue
			}
		}

		_, err = mc.UploadArtifact(entry.FilePath, entry.MainArtifact)
		if err != nil {
			fmt.Printf("[WARN] Error re-importing %s: %v\n", entry.FilePath, err)
		} else {
			fmt.Printf("[INFO] Successfully re-imported %s in context '%s'\n", entry.FilePath, context)
		}
	}
}

func LoadRegistry(watchFilePath string) (*config.WatchConfig, error) {
	var watchCfg *config.WatchConfig
	watchCfg, err := config.ReadLocalWatchConfig(watchFilePath)
	if err != nil {
		return nil, err
	}

	if watchCfg == nil {
		watchCfg = &config.WatchConfig{}
	}

	return watchCfg, nil
}
