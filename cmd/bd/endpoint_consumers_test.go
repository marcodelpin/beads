package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
	"github.com/steveyegge/beads/internal/storage/dolt"
)

// remoteNoPortWorkspace is a server-mode tracker whose metadata names a remote
// host and no port, with every ambient port input cleared (bda-zqw7 run C).
func remoteNoPortWorkspace(t *testing.T) (string, *configfile.Config) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	for _, k := range []string{"BEADS_TEST_MODE", "BEADS_DOLT_SERVER_PORT", "BEADS_DOLT_PORT",
		"BEADS_DOLT_SERVER_HOST", "BEADS_DOLT_SERVER_SOCKET", "BEADS_DOLT_SHARED_SERVER"} {
		t.Setenv(k, "")
	}
	beadsDir := filepath.Join(t.TempDir(), ".beads")
	if err := os.MkdirAll(beadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := configfile.DefaultConfig()
	cfg.Backend = configfile.BackendDolt
	cfg.DoltMode = configfile.DoltModeServer
	cfg.DoltServerHost = "forgejo-mdp.mdp"
	return beadsDir, cfg
}

// Every cmd/bd consumer that dials or prints the server port of a workspace
// reports what the data path dials: dolt.ResolveServerEndpoint (ADR-0005).
// Before run C the server clone fell back to 3307 for a remote host with no
// port while the data path dialed 3308. (The bootstrap probe helper of the
// original branch is gone upstream; bootstrap dials through serverClonePort.)
func TestEndpointConsumersRemoteNoPortAgreeWithDataPath(t *testing.T) {
	beadsDir, cfg := remoteNoPortWorkspace(t)
	want := dolt.ResolveServerEndpoint(beadsDir, cfg).Port
	if want != doltserver.DefaultSharedServerPort {
		t.Fatalf("authority port %d, want %d", want, doltserver.DefaultSharedServerPort)
	}
	got := map[string]int{
		"serverClonePort":       serverClonePort(beadsDir, cfg),
		"workspaceEndpointPort": workspaceEndpointPort(beadsDir, cfg),
	}
	for name, port := range got {
		if port != want {
			t.Errorf("%s = %d, data path dials %d", name, port, want)
		}
	}
}

// A metadata port and an env port keep their meaning through the authority:
// the env port wins over metadata exactly as on the data path.
func TestEndpointConsumersEnvPortWins(t *testing.T) {
	beadsDir, cfg := remoteNoPortWorkspace(t)
	cfg.DoltServerPort = 4411
	t.Setenv("BEADS_DOLT_SERVER_PORT", "4410")
	want := dolt.ResolveServerEndpoint(beadsDir, cfg).Port
	for name, port := range map[string]int{
		"serverClonePort": serverClonePort(beadsDir, cfg),
	} {
		if port != want {
			t.Errorf("%s = %d, data path dials %d", name, port, want)
		}
	}
}

// Under BEADS_TEST_MODE=1 bootstrap's clone port (serverClonePort, and through
// it the SQL probe, the existing-project refusal and DOLT_CLONE via
// bootstrapServerEndpoint) never names a production port: it is the port the
// data path dials (dolt.ResolveServerEndpoint), or 0 so the caller refuses.
// Before bda-vngi the DialConfig, fresh-clone metadata and external-mode
// default branches returned 3307 while the data path dialed 1. The host is
// db.invalid: nothing here dials.
func TestServerClonePortTestModeNeverNamesAProductionPort(t *testing.T) {
	// exact >= 0 pins the port: the guard leaves a test port alone and keeps
	// an unresolved port 0 (refused by the caller); -1 means "exactly the
	// data path's port", which for a production port is the dead port 1.
	cases := []struct {
		name  string
		exact int
		setup func(t *testing.T, cfg *configfile.Config)
	}{
		{"env port 3307", -1, func(t *testing.T, cfg *configfile.Config) {
			t.Setenv("BEADS_DOLT_SERVER_PORT", "3307")
		}},
		{"fresh-clone metadata port 3307", -1, func(t *testing.T, cfg *configfile.Config) {
			cfg.DoltServerPort = 3307
		}},
		{"external mode no port", -1, func(t *testing.T, cfg *configfile.Config) {
			t.Setenv("BEADS_DOLT_SERVER_MODE", "1")
		}},
		{"env test port 43211 kept", 43211, func(t *testing.T, cfg *configfile.Config) {
			t.Setenv("BEADS_DOLT_SERVER_PORT", "43211")
		}},
		{"no port stays unresolved", 0, func(t *testing.T, cfg *configfile.Config) {}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beadsDir, cfg := remoteNoPortWorkspace(t)
			cfg.DoltServerHost = "db.invalid"
			t.Setenv("BEADS_DOLT_SERVER_MODE", "")
			t.Setenv("BEADS_TEST_SERVER", "")
			t.Setenv("BEADS_PRODUCTION_PORT", "")
			t.Setenv("BEADS_TEST_MODE", "1")
			tc.setup(t, cfg)
			data := dolt.ResolveServerEndpoint(beadsDir, cfg).Port
			got := map[string]int{
				"serverClonePort":         serverClonePort(beadsDir, cfg),
				"bootstrapServerEndpoint": bootstrapServerEndpoint(beadsDir, cfg).port,
			}
			for name, port := range got {
				if tc.exact >= 0 {
					if port != tc.exact {
						t.Errorf("%s = %d under BEADS_TEST_MODE=1, want %d", name, port, tc.exact)
					}
					continue
				}
				if port != data {
					t.Errorf("%s = %d under BEADS_TEST_MODE=1; the data path dials %d (want exactly %d)",
						name, port, data, data)
				}
				if port == dolt.DefaultSQLPort {
					t.Errorf("%s = %d under BEADS_TEST_MODE=1: a production port", name, port)
				}
			}
		})
	}
}
