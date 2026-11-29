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
	"text/tabwriter"

	"github.com/microcks/microcks-cli/pkg/config"
	"github.com/microcks/microcks-cli/pkg/connectors"
	"github.com/microcks/microcks-cli/pkg/errors"
	"github.com/microcks/microcks-cli/pkg/output"
	"github.com/spf13/cobra"
)

type configShowResult struct {
	CurrentContext     string `json:"currentContext"`
	Server             string `json:"server"`
	InsecureTLS        bool   `json:"insecureTLS"`
	AuthTokenPresent   bool   `json:"authTokenPresent"`
	RefreshTokenPresent bool   `json:"refreshTokenPresent"`
	Instance           string `json:"instance,omitempty"`
}

func NewConfigCommand(globalClientOpts *connectors.ClientOptions) *cobra.Command {
	command := &cobra.Command{
		Use:   "config",
		Short: "Inspect Microcks CLI configuration",
	}
	command.AddCommand(newConfigShowCommand(globalClientOpts))
	return command
}

func newConfigShowCommand(globalClientOpts *connectors.ClientOptions) *cobra.Command {
	var outputFormat string

	command := &cobra.Command{
		Use:   "show",
		Short: "Show the active Microcks context",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !output.IsTextOrJSON(outputFormat) {
				return errors.Wrapf(errors.KindUsage, "--output must be one of: text, json")
			}

			localCfg, err := config.ReadLocalConfig(globalClientOpts.ConfigPath)
			if err != nil {
				return errors.Wrap(errors.KindEnvironment, err)
			}
			if localCfg == nil {
				return errors.Wrapf(errors.KindUsage, "no local config found at %s", globalClientOpts.ConfigPath)
			}

			ctx, err := localCfg.ResolveContext("")
			if err != nil {
				return errors.Wrap(errors.KindEnvironment, err)
			}
			result := configShowResult{
				CurrentContext:      ctx.Name,
				Server:              ctx.Server.Server,
				InsecureTLS:         ctx.Server.InsecureTLS,
				AuthTokenPresent:    ctx.User.AuthToken != "",
				RefreshTokenPresent: ctx.User.RefreshToken != "",
				Instance:            ctx.Instance.Name,
			}

			if outputFormat == "json" {
				return errors.Wrap(errors.KindEnvironment, output.WriteJSON(os.Stdout, result))
			}
			return printConfigShow(result)
		},
	}
	command.Flags().StringVar(&outputFormat, "output", "text", "Output format: text or json")
	return command
}

func printConfigShow(result configShowResult) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "CURRENT CONTEXT\tSERVER\tINSECURE TLS\tAUTH TOKEN\tREFRESH TOKEN\tINSTANCE"); err != nil {
		return errors.Wrap(errors.KindEnvironment, err)
	}
	instance := result.Instance
	if instance == "" {
		instance = "-"
	}
	if _, err := fmt.Fprintf(w, "%s\t%s\t%t\t%s\t%s\t%s\n",
		result.CurrentContext,
		result.Server,
		result.InsecureTLS,
		presenceLabel(result.AuthTokenPresent),
		presenceLabel(result.RefreshTokenPresent),
		instance,
	); err != nil {
		return errors.Wrap(errors.KindEnvironment, err)
	}
	if err := w.Flush(); err != nil {
		return errors.Wrap(errors.KindEnvironment, err)
	}
	return nil
}

func presenceLabel(present bool) string {
	if present {
		return "present"
	}
	return "absent"
}
