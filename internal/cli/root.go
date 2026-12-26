// Package cli defines the tango-stack commands.
package cli

import "github.com/spf13/cobra"

const version = "0.2.0"

func NewRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:          "tango-stack",
		Short:        "Generate a customizable TanStack Start and Go Clean Architecture project",
		Version:      version,
		SilenceUsage: true,
	}
	root.AddCommand(newCommand())

	return root
}
