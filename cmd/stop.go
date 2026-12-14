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
	"log"
	"slices"

	"github.com/microcks/microcks-cli/pkg/config"
	"github.com/microcks/microcks-cli/pkg/connectors"
	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/spf13/cobra"
)

func NewStopCommand(globalClientOpts *connectors.ClientOptions) *cobra.Command {

	var stopCmd = &cobra.Command{
		Use:   "stop",
		Short: "stop microcks instance",
		Long:  "stop microcks instance",
		RunE: func(cmd *cobra.Command, args []string) error {
			contextName := globalClientOpts.Context
			if contextName == "" && cmd.Flags().Changed("microcks-context") {
				return errors.Wrapf(errors.KindUsage, "--microcks-context requires a non-empty context name")
			}

			configFile := globalClientOpts.ConfigPath
			localConfig, err := config.ReadLocalConfig(configFile)
			if err != nil {
				return err
			}

			if localConfig == nil {
				if contextName != "" {
					return errors.Wrapf(errors.KindNotFound, "context %q does not exist: local config not found", contextName)
				}
				fmt.Println("Config not found, nothing to stop")
				return nil
			}

			ctx, err := localConfig.ResolveContext(contextName)
			if err != nil {
				if contextName != "" {
					return errors.Wrap(errors.KindNotFound, err)
				}
				return err
			}
			instance := ctx.Instance

			if instance.Name == "" {
				fmt.Println("No instance is associated with this context")
				return nil
			}

			containerClient, err := connectors.NewContainerClient(instance.Driver)
			if err != nil {
				return errors.Wrap(errors.KindEnvironment, err)
			}
			defer containerClient.CloseClient()

			exists, err := containerClient.ContainerExists(instance.ContainerID)
			if err != nil {
				return errors.Wrap(errors.KindEnvironment, err)
			}
			if !exists {
				fmt.Printf("Container for instance %s no longer exists\n", instance.Name)
				fmt.Printf("Run 'microcks start --name %s' to bring the container back\n", instance.Name)
			} else {
				if err := containerClient.StopContainer(instance.ContainerID); err != nil {
					return errors.Wrap(errors.KindEnvironment, fmt.Errorf("failed to stop container: %w", err))
				}
				fmt.Println("")
				log.Printf("Instance %s stopped successfully", instance.Name)
			}
			// update configs

			if instance.AutoRemove {
				_, ok := localConfig.RemoveContext(ctx.Name)
				if !ok {
					return errors.Wrapf(errors.KindNotFound, "context %q does not exist", ctx.Name)
				}
				if !slices.ContainsFunc(localConfig.Contexts, func(ref config.ContextRef) bool {
					return ref.Server == ctx.Server.Server
				}) {
					localConfig.RemoveServer(ctx.Server.Server)
					localConfig.RemoveAuth(ctx.Server.Server)
				}
				if !slices.ContainsFunc(localConfig.Contexts, func(ref config.ContextRef) bool {
					return ref.User == ctx.User.Name
				}) {
					localConfig.RemoveUser(ctx.User.Name)
				}
				localConfig.RemoveInstance(instance.ContainerID)

				if localConfig.CurrentContext == ctx.Name {
					localConfig.CurrentContext = ""
				}
				log.Printf("Instance %s removed successfully", instance.Name)
			} else {
				instance.Status = "Exited"
				localConfig.UpsertInstance(instance)
				log.Printf("Instance %s status updated to Exited", instance.Name)
			}
			return config.WriteLocalConfig(*localConfig, configFile)
		},
	}

	return stopCmd
}
