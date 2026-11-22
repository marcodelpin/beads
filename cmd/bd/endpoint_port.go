package main

import (
	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/storage/dolt"
)

// workspaceEndpointPort is the Dolt server port the data path dials for
// beadsDir: the storage authority's port (dolt.ResolveDialEndpoint,
// ADR-0005). The cmd/bd consumers that dial or print that port without
// opening a store ask here, so init, show and the data commands cannot
// disagree (bda-zqw7). A nil cfg is read from beadsDir. 0 means no port is
// resolved yet (a host whose server auto-start allocates one).
func workspaceEndpointPort(beadsDir string, cfg *configfile.Config) int {
	return dolt.ResolveDialEndpoint(beadsDir, cfg).Port
}
