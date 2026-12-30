package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/baldaworks/acprun/internal/resolver"
)

func newResolveCmd() *cobra.Command {
	var platformOverride string
	var formatOverride string
	var asJSON bool
	var noDownload bool

	cmd := &cobra.Command{
		Use:   "resolve <agent-id> [-- extra-args...]",
		Short: "Resolve an agent's execution vector without running the process",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			agentID := args[0]
			extraArgs := args[1:]

			client, id, err := selectRegistry(agentID)
			if err != nil {
				return err
			}
			res := getResolver(client)

			agent, err := client.GetAgent(cmd.Context(), id)
			if err != nil {
				return offlineHint(err, agentID, platformOverride)
			}

			resolved, err := res.Resolve(cmd.Context(), agent, resolver.ResolveOptions{
				Platform:   platformOverride,
				Format:     formatOverride,
				NoDownload: noDownload || globals.offline,
				ExtraArgs:  extraArgs,
			})
			if err != nil {
				return fmt.Errorf("failed to resolve agent %q: %w", agentID, offlineHint(err, agentID, platformOverride))
			}

			resolved.AgentID = agentID
			if asJSON {
				data, err := json.MarshalIndent(resolved, "", "  ")
				if err != nil {
					return err
				}
				cmd.Println(string(data))
				return nil
			}

			cmd.Printf("Agent:       %s (version %s)\n", resolved.AgentID, resolved.Version)
			cmd.Printf("Format:      %s\n", resolved.Format)
			cmd.Printf("Executable:  %s\n", resolved.Executable)
			if len(resolved.Args) > 0 {
				cmd.Printf("Args:        %s\n", strings.Join(resolved.Args, " "))
			}
			if resolved.WorkingDir != "" {
				cmd.Printf("WorkingDir:  %s\n", resolved.WorkingDir)
			}
			if len(resolved.Env) > 0 {
				cmd.Println("Environment:")
				for k, v := range resolved.Env {
					cmd.Printf("  %s=%s\n", k, v)
				}
			}

			return nil
		},
	}

	cmd.Flags().StringVarP(&platformOverride, "platform", "p", "", "Target platform (e.g. linux-x86_64, darwin-aarch64)")
	cmd.Flags().StringVarP(&formatOverride, "format", "f", "", "Distribution format override: binary, npx, uvx")
	cmd.Flags().BoolVar(&asJSON, "json", false, "Output resolved command vector as JSON")
	cmd.Flags().BoolVar(&noDownload, "no-download", false, "Do not download binary archive if missing from cache")

	return cmd
}
