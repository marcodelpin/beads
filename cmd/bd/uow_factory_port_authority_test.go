package main

import (
	"context"
	"testing"
	"time"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
	"github.com/steveyegge/beads/internal/storage/dolt"
	"github.com/stretchr/testify/require"
)

// bd serve on a remote tracker with no port must dial the port the CLI data
// path dials (the shared-server default), not refuse with "cannot determine
// the Dolt server port" (bda-zqw7, ADR-0005).
func TestResolveServerModeUOWTopology_RemoteHostNoPortTakesAuthorityPort(t *testing.T) {
	beadsDir := serverModeBeadsDir(t, &configfile.Config{
		DoltServerHost: "forgejo-mdp.mdp",
		DoltDatabase:   "beads_serve",
	})
	t.Setenv("HOME", t.TempDir())
	t.Setenv("BEADS_TEST_MODE", "")
	t.Setenv("BEADS_DOLT_PORT", "")
	t.Setenv("BEADS_DOLT_SERVER_SOCKET", "")
	t.Setenv("BEADS_DOLT_SHARED_SERVER", "")

	noSocket := func(string, string, int, time.Duration) string { return "" }
	topology, err := resolveServerModeUOWTopologyWithTransportResolver(context.Background(), beadsDir, noSocket)
	require.NoError(t, err)
	fileCfg, err := configfile.Load(beadsDir)
	require.NoError(t, err)
	want := dolt.ResolveServerEndpoint(beadsDir, fileCfg)
	require.Equal(t, doltserver.DefaultSharedServerPort, want.Port)
	require.Equal(t, want.Port, topology.External.Port)
	require.Equal(t, want.Host, topology.External.Host)
}
