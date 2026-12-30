package cli

import (
	"encoding/json"
	"strings"

	"github.com/spf13/cobra"
)

func newInfoCmd() *cobra.Command {
	var asJSON bool

	cmd := &cobra.Command{
		Use:     "info <agent-id>",
		Aliases: []string{"show"},
		Short:   "Display detailed metadata and distributions for an agent",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			agentID := args[0]
			client, id, err := selectRegistry(agentID)
			if err != nil {
				return err
			}

			agent, err := client.GetAgent(cmd.Context(), id)
			if err != nil {
				return offlineHint(err, agentID, "")
			}

			agent.ID = agentID
			if asJSON {
				data, err := json.MarshalIndent(agent, "", "  ")
				if err != nil {
					return err
				}
				cmd.Println(string(data))
				return nil
			}

			cmd.Printf("ID:           %s\n", agent.ID)
			cmd.Printf("Name:         %s\n", agent.Name)
			cmd.Printf("Version:      %s\n", agent.Version)
			if agent.Description != "" {
				cmd.Printf("Description:  %s\n", agent.Description)
			}
			if len(agent.Authors) > 0 {
				cmd.Printf("Authors:      %s\n", strings.Join(agent.Authors, ", "))
			}
			if agent.License != "" {
				cmd.Printf("License:      %s\n", agent.License)
			}
			if agent.Website != "" {
				cmd.Printf("Website:      %s\n", agent.Website)
			}
			if agent.Repository != "" {
				cmd.Printf("Repository:   %s\n", agent.Repository)
			}

			cmd.Println("\nDistributions:")
			if len(agent.Distribution.Binary) > 0 {
				cmd.Println("  Binary:")
				for platform, target := range agent.Distribution.Binary {
					cmd.Printf("    - Platform: %s\n", platform)
					cmd.Printf("      Archive:  %s\n", target.Archive)
					cmd.Printf("      Command:  %s\n", target.Cmd)
					if len(target.Args) > 0 {
						cmd.Printf("      Args:     %v\n", target.Args)
					}
					if target.SHA256 != "" {
						cmd.Printf("      SHA256:   %s\n", target.SHA256)
					}
				}
			}
			if agent.Distribution.NPX != nil {
				cmd.Println("  NPX:")
				cmd.Printf("    Package:  %s\n", agent.Distribution.NPX.Package)
				if len(agent.Distribution.NPX.Args) > 0 {
					cmd.Printf("    Args:     %v\n", agent.Distribution.NPX.Args)
				}
				if len(agent.Distribution.NPX.Env) > 0 {
					cmd.Printf("    Env:      %v\n", agent.Distribution.NPX.Env)
				}
			}
			if agent.Distribution.UVX != nil {
				cmd.Println("  UVX:")
				cmd.Printf("    Package:  %s\n", agent.Distribution.UVX.Package)
				if len(agent.Distribution.UVX.Args) > 0 {
					cmd.Printf("    Args:     %v\n", agent.Distribution.UVX.Args)
				}
				if len(agent.Distribution.UVX.Env) > 0 {
					cmd.Printf("    Env:      %v\n", agent.Distribution.UVX.Env)
				}
			}

			return nil
		},
	}

	cmd.Flags().BoolVar(&asJSON, "json", false, "Output agent metadata as JSON")

	return cmd
}
