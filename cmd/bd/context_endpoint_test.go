//go:build cgo

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
	"github.com/steveyegge/beads/internal/storage/contextinfo"
)

// TestContextRoutesResolveOneServerEndpoint: both `bd context` routes (the
// direct one and the contextinfo provider behind the proxied route, GET
// /v0/beads/context and bd serve) report the server host and port the data
// path dials, through dolt.ResolveServerEndpoint (bda-zqw7, ADR-0005). A
// remote host with no port file resolves to the shared-server default on
// both; before, the provider read doltserver.DefaultConfig and said 0.
func TestContextRoutesResolveOneServerEndpoint(t *testing.T) {
	t.Setenv("BEADS_TEST_MODE", "")
	t.Setenv("BEADS_DOLT_SERVER_PORT", "")
	t.Setenv("BEADS_DOLT_PORT", "")
	t.Setenv("BEADS_DOLT_SERVER_HOST", "")
	t.Setenv("BEADS_DOLT_SERVER_SOCKET", "")
	t.Setenv("BEADS_DOLT_SHARED_SERVER", "")

	dir := t.TempDir()
	initGitRepoAt(t, dir)
	beadsDir := filepath.Join(dir, ".beads")
	if err := os.MkdirAll(beadsDir, 0o755); err != nil {
		t.Fatalf("mkdir .beads: %v", err)
	}
	cfg := &configfile.Config{
		Backend:        configfile.BackendDolt,
		DoltMode:       configfile.DoltModeServer,
		DoltServerHost: "dolt.remote.invalid",
		ProjectID:      "proj-remote",
	}
	if err := cfg.Save(beadsDir); err != nil {
		t.Fatalf("save metadata.json: %v", err)
	}
	t.Chdir(dir)
	t.Setenv("BEADS_DIR", beadsDir)
	resetRepoCachesForTest(t)

	provider, err := contextinfo.NewContextProvider(dir, Version).ContextUseCase().GetContextInfo(t.Context())
	if err != nil {
		t.Fatalf("provider route: %v", err)
	}
	direct := directContextSnapshot(t, beadsDir)

	if provider.ServerHost != direct.ServerHost || provider.ServerPort != direct.ServerPort {
		t.Errorf("routes differ: provider %s:%d, direct %s:%d",
			provider.ServerHost, provider.ServerPort, direct.ServerHost, direct.ServerPort)
	}
	if want := doltserver.DefaultSharedServerPort; provider.ServerPort != want || direct.ServerPort != want {
		t.Errorf("remote host with no port: provider %d, direct %d, want %d (the port the data path dials)",
			provider.ServerPort, direct.ServerPort, want)
	}
}
