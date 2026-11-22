package dolt

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
)

// TestResolveDialEndpointAppliesTestModeGuard pins the bda-zqw7 /refute P1:
// the endpoint every reporting or dialing consumer reads
// (ResolveDialEndpoint) must carry New's BEADS_TEST_MODE guard, so under
// test mode it never names a production port the data path refuses. The
// port must equal ResolveServerEndpoint's, the resolution dolt.New dials,
// except for an unresolved port (0 here, New's stand-in 1 there).
func TestResolveDialEndpointAppliesTestModeGuard(t *testing.T) {
	for _, tc := range []struct {
		name    string
		envPort string
	}{
		{name: "env production port 3307", envPort: "3307"},
		{name: "no port", envPort: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			beadsDir := filepath.Join(t.TempDir(), ".beads")
			if err := os.MkdirAll(beadsDir, 0o755); err != nil {
				t.Fatal(err)
			}
			cfg := configfile.DefaultConfig()
			cfg.Backend = configfile.BackendDolt
			cfg.DoltMode = configfile.DoltModeServer
			cfg.DoltServerHost = "db.invalid"
			t.Setenv("BEADS_TEST_MODE", "1")
			t.Setenv("BEADS_TEST_SERVER", "")
			t.Setenv("BEADS_DOLT_SERVER_PORT", tc.envPort)
			t.Setenv("BEADS_DOLT_PORT", "")
			t.Setenv("BEADS_DOLT_SERVER_HOST", "")
			t.Setenv("BEADS_DOLT_SERVER_SOCKET", "")

			data := ResolveServerEndpoint(beadsDir, cfg).Port
			dial := ResolveDialEndpoint(beadsDir, cfg).Port
			if tc.envPort == "" {
				// Unresolved: New dials its stand-in 1, the dial endpoint
				// answers 0 so its consumer refuses and dials nothing.
				if data != 1 || dial != 0 {
					t.Errorf("no port: ResolveDialEndpoint port = %d, data path = %d; want 0 and the stand-in 1", dial, data)
				}
				return
			}
			if dial != data {
				t.Errorf("ResolveDialEndpoint port = %d, data path (ResolveServerEndpoint) = %d", dial, data)
			}
			if dial == DefaultSQLPort || dial == 0 {
				t.Errorf("test mode: ResolveDialEndpoint port = %d, want the guard's port", dial)
			}
		})
	}
}

// TestTestModeStorePortIsNewsGuard pins TestModeStorePort, the port bd dolt
// status reports for bd's own server: under BEADS_TEST_MODE=1 it is what
// ResolveServerEndpoint (the port New dials) gives for the same port file,
// a production port-file port and no port both 1; outside test mode the
// port is unchanged (bda-zqw7 run 7).
func TestTestModeStorePortIsNewsGuard(t *testing.T) {
	const filePort = 43211
	for _, tc := range []struct {
		name     string
		testMode string
		portFile bool
		want     int
	}{
		{"test mode port file", "1", true, 1},
		{"test mode no port", "1", false, 1},
		{"no test mode port file", "", true, filePort},
		{"no test mode no port", "", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			beadsDir := filepath.Join(t.TempDir(), ".beads")
			if err := os.MkdirAll(beadsDir, 0o755); err != nil {
				t.Fatal(err)
			}
			port := 0
			if tc.portFile {
				port = filePort
				if err := os.WriteFile(filepath.Join(beadsDir, "dolt-server.port"), []byte("43211"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, k := range []string{"BEADS_TEST_SERVER", "BEADS_PRODUCTION_PORT", "BEADS_DOLT_SERVER_PORT",
				"BEADS_DOLT_PORT", "BEADS_DOLT_SERVER_HOST", "BEADS_DOLT_SERVER_SOCKET", "BEADS_DOLT_SHARED_SERVER"} {
				t.Setenv(k, "")
			}
			t.Setenv("BEADS_TEST_MODE", tc.testMode)
			got := TestModeStorePort(beadsDir, port)
			if got != tc.want {
				t.Errorf("TestModeStorePort(%d) = %d, want %d", port, got, tc.want)
			}
			if tc.testMode == "1" {
				if data := ResolveServerEndpoint(beadsDir, configfile.DefaultConfig()).Port; got != data {
					t.Errorf("TestModeStorePort(%d) = %d, the data path dials %d", port, got, data)
				}
			}
		})
	}
}
