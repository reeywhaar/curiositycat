// Command curiositycat is a sidecar that provides a challenge to distinguish crawlers from users.
package main

import (
	"os"
	"time"

	"curiositycat/internal/cli"
)

func main() {
	// Every time this logs is UTC, whatever TZ says: the image carries no zone database.
	time.Local = time.UTC
	os.Exit(cli.Execute())
}
