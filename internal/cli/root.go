// Package cli is curiositycat's command line: the server, and what the image asks it.
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"curiositycat/internal/app"
)

func root() *cobra.Command {
	cmd := &cobra.Command{
		Use:   app.Name,
		Short: "Provides a challenge to distinguish crawlers from users",
		Long: "curiositycat is asked by a reverse proxy about every request, and answers\n" +
			"either that it may pass, or with a page that solves a small proof of work\n" +
			"and comes back with a cookie.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.SetOut(os.Stdout)
	cmd.AddCommand(serveCmd(), healthcheckCmd(), versionCmd())
	return cmd
}

// Execute runs the command line and returns a process exit code.
func Execute() int {
	if err := root().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, app.Name+":", err)
		return 1
	}
	return 0
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version this binary was built from",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.Println(app.Version)
			return nil
		},
	}
}
