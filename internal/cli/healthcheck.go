package cli

import (
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"curiositycat/internal/app"
)

// healthcheckCmd is what the image's HEALTHCHECK runs, so the container needs no HTTP client
// of its own and a wedged process fails it.
func healthcheckCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "healthcheck",
		Short: "Ask the running server whether it is well",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client := &http.Client{Timeout: 3 * time.Second}
			resp, err := client.Get("http://127.0.0.1" + app.ListenAddr + "/healthz")
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("healthz answered %s", resp.Status)
			}
			return nil
		},
	}
}
