package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
	"github.com/steveyegge/beads/internal/storage/dolt"
)

// TestServerEndpointAuthority is the successor of TestExternalStatusPort
// (bda-guxr): the CLI no longer resolves the port itself, it reports what
// dolt.ResolveServerEndpoint returns, the resolution dolt.New applies
// (ADR-0005). A remote host with no port gets the shared-server default
// outside test mode and without a socket; a local host keeps 0 (auto-start
// allocates); an env port wins; test mode never yields the default; a socket
// is kept and suppresses the TCP default.
func TestServerEndpointAuthority(t *testing.T) {
	cases := []struct {
		name          string
		host, socket  string
		envPort       string
		testMode      string
		wantPort      int
		wantSocket    string
		wantDefaulted bool
	}{
		{name: "remote no port", host: "forgejo-mdp.mdp", wantPort: doltserver.DefaultSharedServerPort, wantDefaulted: true},
		{name: "local no port", host: "127.0.0.1", wantPort: 0},
		{name: "remote env port", host: "forgejo-mdp.mdp", envPort: "4410", wantPort: 4410},
		{name: "remote test mode", host: "forgejo-mdp.mdp", testMode: "1", wantPort: 1},
		{name: "remote socket", host: "forgejo-mdp.mdp", socket: "/run/dolt/a.sock", wantPort: 0, wantSocket: "/run/dolt/a.sock"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beadsDir := filepath.Join(t.TempDir(), ".beads")
			if err := os.MkdirAll(beadsDir, 0755); err != nil {
				t.Fatal(err)
			}
			cfg := configfile.DefaultConfig()
			cfg.Backend = configfile.BackendDolt
			cfg.DoltMode = configfile.DoltModeServer
			cfg.DoltServerHost = tc.host
			cfg.DoltServerSocket = tc.socket
			t.Setenv("BEADS_DOLT_SERVER_PORT", tc.envPort)
			t.Setenv("BEADS_DOLT_PORT", "")
			t.Setenv("BEADS_DOLT_SERVER_HOST", "")
			t.Setenv("BEADS_DOLT_SERVER_SOCKET", "")
			t.Setenv("BEADS_TEST_MODE", tc.testMode)
			ep := dolt.ResolveServerEndpoint(beadsDir, cfg)
			if ep.Port != tc.wantPort || ep.Socket != tc.wantSocket || ep.RemoteDefaulted != tc.wantDefaulted {
				t.Errorf("ResolveServerEndpoint = %+v, want port %d socket %q defaulted %t",
					ep, tc.wantPort, tc.wantSocket, tc.wantDefaulted)
			}
		})
	}
}

// TestDoltShowRemoteHostNoPort pins bda-zqw7: `bd dolt show` must report the
// port the data commands dial for a tracker whose metadata names a remote
// host and carries no dolt-server.port (guxr fixed status only; show kept
// printing the raw port 0 and tested reachability on host:0).
func TestDoltShowRemoteHostNoPort(t *testing.T) {
	tmpDir := t.TempDir()
	beadsDir := filepath.Join(tmpDir, ".beads")
	if err := os.MkdirAll(beadsDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfg := configfile.DefaultConfig()
	cfg.Backend = configfile.BackendDolt
	cfg.DoltMode = configfile.DoltModeServer
	cfg.DoltDatabase = "testdb"
	cfg.DoltServerHost = "forgejo-mdp.mdp"
	if err := cfg.Save(beadsDir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BEADS_DIR", beadsDir)
	t.Setenv("BEADS_DOLT_SERVER_PORT", "")
	t.Setenv("BEADS_DOLT_PORT", "")
	t.Setenv("BEADS_TEST_MODE", "") // the production remote default; test mode is pinned separately
	oldCwd, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldCwd) }()

	origJSON, origServer := jsonOutput, serverMode
	defer func() { jsonOutput, serverMode = origJSON, origServer }()
	jsonOutput = true
	serverMode = true

	out := captureDoltShowOutput(t)
	var result map[string]any
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("show output not pure JSON: %v: %s", err, out)
	}
	if got, _ := result["port"].(float64); int(got) != doltserver.DefaultSharedServerPort {
		t.Errorf("show port = %v, want %d (output: %s)", result["port"], doltserver.DefaultSharedServerPort, out)
	}
}

// setupRemoteShowWorkspace writes a server-mode metadata.json naming a remote
// host with no port, optionally with a socket, and points the CLI at it.
func setupRemoteShowWorkspace(t *testing.T, socket string) {
	t.Helper()
	tmpDir := t.TempDir()
	beadsDir := filepath.Join(tmpDir, ".beads")
	if err := os.MkdirAll(beadsDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfg := configfile.DefaultConfig()
	cfg.Backend = configfile.BackendDolt
	cfg.DoltMode = configfile.DoltModeServer
	cfg.DoltDatabase = "testdb"
	cfg.DoltServerHost = "forgejo-mdp.mdp"
	cfg.DoltServerSocket = socket
	if err := cfg.Save(beadsDir); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BEADS_DIR", beadsDir)
	t.Setenv("BEADS_DOLT_SERVER_PORT", "")
	t.Setenv("BEADS_DOLT_PORT", "")
	t.Setenv("BEADS_DOLT_SERVER_HOST", "")
	t.Setenv("BEADS_DOLT_SERVER_SOCKET", "")
	t.Chdir(tmpDir)
}

// showJSON runs `bd dolt show --json` (with the connection test when asked)
// and returns the decoded object.
func showJSON(t *testing.T, testConnection bool) map[string]any {
	t.Helper()
	origJSON, origServer := jsonOutput, serverMode
	t.Cleanup(func() { jsonOutput, serverMode = origJSON, origServer })
	jsonOutput = true
	serverMode = true

	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := showDoltConfig(testConnection)
	os.Stdout = oldStdout
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil {
		t.Fatalf("showDoltConfig: %v", runErr)
	}
	var result map[string]any
	if err := json.Unmarshal(out, &result); err != nil {
		t.Fatalf("show output not pure JSON: %v: %s", err, out)
	}
	return result
}

// TestDoltShowRemoteHostTestModeNeverDefaults pins the codex zqw7-r1 P1: in
// BEADS_TEST_MODE a remote host with no port must never be reported as the
// production shared-server port: the remote default is skipped in test mode.
// Since the /refute of the forward-port it also pins report == dial: show
// reports exactly the port the data path dials
// (dolt.ResolveServerEndpoint, the test-mode guard's port), with and without
// a production port in BEADS_DOLT_SERVER_PORT; with no port at all it reports
// 0 where New dials its stand-in 1 (wantReportedPort, bda-zqw7 run 5). The dial itself goes through
// upstream's doltserver.Endpoint.Probe, whose transport tests cover it.
func TestDoltShowRemoteHostTestModeNeverDefaults(t *testing.T) {
	for _, envPort := range []string{"", "3307"} {
		t.Run("BEADS_DOLT_SERVER_PORT="+envPort, func(t *testing.T) {
			setupRemoteShowWorkspace(t, "")
			t.Setenv("BEADS_TEST_MODE", "1")
			t.Setenv("BEADS_DOLT_SERVER_PORT", envPort)
			beadsDir := os.Getenv("BEADS_DIR")
			cfg, err := configfile.Load(beadsDir)
			if err != nil || cfg == nil {
				t.Fatalf("load metadata: %v", err)
			}
			dataPort := dolt.ResolveServerEndpoint(beadsDir, cfg).Port
			want := wantReportedPort(t, envPort, dataPort)

			result := showJSON(t, false)
			got, _ := result["port"].(float64)
			if int(got) != want {
				t.Errorf("test mode: show port = %v, want %d (data path dials %d)", result["port"], want, dataPort)
			}
			if int(got) == doltserver.DefaultSharedServerPort || int(got) == dolt.DefaultSQLPort {
				t.Errorf("test mode: show port = %v, a production port", result["port"])
			}
		})
	}
}

// TestDoltShowRemoteHostSocketUsesSocket pins the codex zqw7-r1 P1: with a
// socket configured, show reports the socket (as the storage layer dials
// it), never a TCP default on the remote host.
func TestDoltShowRemoteHostSocketUsesSocket(t *testing.T) {
	setupRemoteShowWorkspace(t, "/run/dolt/zqw7.sock")
	t.Setenv("BEADS_TEST_MODE", "")

	result := showJSON(t, false)
	if got, _ := result["socket"].(string); got != "/run/dolt/zqw7.sock" {
		t.Errorf("show socket = %v, want /run/dolt/zqw7.sock", result["socket"])
	}
	if got, _ := result["port"].(float64); int(got) == doltserver.DefaultSharedServerPort {
		t.Errorf("socket workspace: show port = %v, must not be the TCP default %d", result["port"], doltserver.DefaultSharedServerPort)
	}
}
