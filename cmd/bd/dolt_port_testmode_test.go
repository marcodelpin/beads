package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/storage/dolt"
)

// The bd-zqw7 /refute findings (2026-11-20): under BEADS_TEST_MODE the
// consumers that report or dial the server (bd dolt show, bd dolt status,
// the raw opener behind bd dolt clean-databases) must use the port the data
// path dials, dolt.ResolveServerEndpoint(...).Port, which carries New's
// test-mode guard. The forward-port had them on an unguarded resolution:
// with BEADS_DOLT_SERVER_PORT=3307 the raw opener dialed 3307 (production)
// and status reported the 3308 shared-server default the data path never
// dials in test mode. The host is db.invalid (RFC 6761), so a dial that
// escapes the guard reaches nothing.

// testModeRemoteWorkspace writes a server-mode metadata.json naming
// db.invalid with no port, sets BEADS_TEST_MODE=1 and envPort, points the
// CLI at the workspace and returns it with the data path's port.
func testModeRemoteWorkspace(t *testing.T, envPort string) (beadsDir string, cfg *configfile.Config, dataPort int) {
	t.Helper()
	tmpDir := t.TempDir()
	beadsDir = filepath.Join(tmpDir, ".beads")
	if err := os.MkdirAll(beadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg = configfile.DefaultConfig()
	cfg.Backend = configfile.BackendDolt
	cfg.DoltMode = configfile.DoltModeServer
	cfg.DoltDatabase = "testdb"
	cfg.DoltServerHost = "db.invalid"
	if err := cfg.Save(beadsDir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BEADS_DIR", beadsDir)
	t.Setenv("BEADS_TEST_MODE", "1")
	t.Setenv("BEADS_TEST_SERVER", "")
	t.Setenv("BEADS_DOLT_SERVER_PORT", envPort)
	t.Setenv("BEADS_DOLT_PORT", "")
	t.Setenv("BEADS_DOLT_SERVER_HOST", "")
	t.Setenv("BEADS_DOLT_SERVER_SOCKET", "")
	t.Setenv("BEADS_DOLT_PASSWORD", "")
	t.Chdir(tmpDir)
	dataPort = dolt.ResolveServerEndpoint(beadsDir, cfg).Port
	if dataPort == dolt.DefaultSQLPort || dataPort == 0 {
		t.Fatalf("data path port = %d under test mode, want the guard's port", dataPort)
	}
	return beadsDir, cfg, dataPort
}

// wantReportedPort is the port a consumer that reports or dials the server
// must name under BEADS_TEST_MODE for the data path's port dataPort: the same
// port, except for an unresolved one. New dials the stand-in port 1 there
// (applyTestModePortGuard); ResolveDialEndpoint answers 0 instead, so the
// consumer reports "no port" or refuses with the advice to pin one and dials
// nothing (bda-zqw7 run 5). Neither is ever a production port.
func wantReportedPort(t *testing.T, envPort string, dataPort int) int {
	t.Helper()
	if envPort != "" {
		return dataPort
	}
	if dataPort != 1 {
		t.Fatalf("no port: data path port = %d, want the test-mode stand-in 1", dataPort)
	}
	return 0
}

var testModePortCases = []struct {
	name    string
	envPort string
}{
	{name: "env production port 3307", envPort: "3307"},
	{name: "no port", envPort: ""},
}

func TestDoltShowTestModeReportsDataPathPort(t *testing.T) {
	for _, tc := range testModePortCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, dataPort := testModeRemoteWorkspace(t, tc.envPort)
			want := wantReportedPort(t, tc.envPort, dataPort)
			result := showJSON(t, false)
			if got, _ := result["port"].(float64); int(got) != want {
				t.Errorf("show port = %v, want %d (data path dials %d)", result["port"], want, dataPort)
			}
		})
	}
}

func TestDoltStatusTestModeReportsDataPathPort(t *testing.T) {
	for _, tc := range testModePortCases {
		t.Run(tc.name, func(t *testing.T) {
			beadsDir, cfg, dataPort := testModeRemoteWorkspace(t, tc.envPort)
			origJSON := jsonOutput
			t.Cleanup(func() { jsonOutput = origJSON })
			jsonOutput = true

			oldStdout := os.Stdout
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			os.Stdout = w
			var stderr string
			stderr = captureStderr(t, func() { runExternalDoltStatus(beadsDir, cfg) })
			os.Stdout = oldStdout
			_ = w.Close()
			out, _ := io.ReadAll(r)
			var result map[string]any
			if err := json.Unmarshal(out, &result); err != nil {
				t.Fatalf("status output not pure JSON: %v: %s", err, out)
			}
			want := wantReportedPort(t, tc.envPort, dataPort)
			if got, _ := result["port"].(float64); int(got) != want {
				t.Errorf("status port = %v, want %d (data path dials %d; stderr: %s)", result["port"], want, dataPort, stderr)
			}
			if strings.Contains(stderr, "defaulting to") {
				t.Errorf("test mode: status announced a default the data path does not apply: %s", stderr)
			}
		})
	}
}

func TestRawOpenerTestModeDialsDataPathPort(t *testing.T) {
	for _, tc := range testModePortCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, dataPort := testModeRemoteWorkspace(t, tc.envPort)
			var openErr error
			stderr := captureStderr(t, func() {
				db, _, cleanup, err := openDoltServerConnectionAt()
				openErr = err
				if db != nil && cleanup != nil {
					cleanup()
				}
			})
			if openErr == nil {
				t.Fatalf("raw opener reached a server at db.invalid")
			}
			if wantReportedPort(t, tc.envPort, dataPort) == 0 {
				if !strings.Contains(stderr, "pin its port") || strings.Contains(stderr, "db.invalid:") {
					t.Errorf("no port: raw opener did not refuse with the advice to pin the port, dialing nothing:\n%s", stderr)
				}
			} else if want := fmt.Sprintf("db.invalid:%d", dataPort); !strings.Contains(stderr, want) {
				t.Errorf("raw opener stderr does not name %s (the data path's port):\n%s", want, stderr)
			}
			if strings.Contains(stderr, ":3307") || strings.Contains(stderr, ":3308") {
				t.Errorf("test mode: raw opener named a production port:\n%s", stderr)
			}
		})
	}
}

// TestInitSummaryNamesTheRemoteDefaultTheStoreDials pins the bda-zqw7
// /refute wrong-layer finding (b): bd init --server-host <remote> with no
// port writes metadata with dolt_mode server, so doltserver.DialConfig
// resolves no port, while the store dials the shared-server default. The
// summary must name the port the store dials, not "(no port pinned)".
func TestInitSummaryNamesTheRemoteDefaultTheStoreDials(t *testing.T) {
	clonePortTestEnv(t)
	t.Setenv("BEADS_TEST_MODE", "") // the production remote default; test mode never applies it
	t.Setenv("BEADS_CEILING_DIRECTORIES", "")
	root := t.TempDir()
	beadsDir := filepath.Join(root, ".beads")
	if err := os.MkdirAll(beadsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	meta := &configfile.Config{Backend: configfile.BackendDolt, DoltMode: configfile.DoltModeServer, DoltDatabase: "rig", DoltServerHost: "db.invalid"}
	if err := meta.Save(beadsDir); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	t.Setenv("BEADS_DIR", beadsDir)
	data := dolt.ResolveServerEndpoint(beadsDir, meta).Port
	if data <= 0 {
		t.Fatalf("data path port = %d, want the shared-server default", data)
	}
	want := fmt.Sprintf("db.invalid:%d", data)
	if got := initSummaryServerAddr(beadsDir, "db.invalid", 0); got != want {
		t.Errorf("initSummaryServerAddr = %q, the store dials %q", got, want)
	}
}
