// Package app holds what this program is, as distinct from what it was told, which is
// internal/config.
package app

// Name is what this program is called.
const Name = "curiositycat"

// ListenAddr is where serve listens, inside the container. Not configurable: remap it with
// `docker run -p 8080:80`.
const ListenAddr = ":80"

// Version is the build this is, stamped at link time:
//
//	-ldflags "-X curiositycat/internal/app.Version=$(git rev-parse --short HEAD)"
var Version = "dev"
