package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
	"github.com/steveyegge/beads/internal/storage/dolt"
)

// clearPortEnv removes every ambient input of the port resolution so the
// assertions see only what the test sets (bda-zqw7, ADR-0005).
func clearPortEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("BEADS_TEST_MODE", "")
	t.Setenv("BEADS_DOLT_SERVER_PORT", "")
	t.Setenv("BEADS_DOLT_PORT", "")
	t.Setenv("BEADS_DOLT_SERVER_HOST", "")
	t.Setenv("BEADS_DOLT_SERVER_SOCKET", "")
	t.Setenv("BEADS_DOLT_SHARED_SERVER", "")
}

// A localhost tracker whose only port source is the legacy BEADS_DOLT_PORT:
// the data path dials that port, so the doctor server checks must too.
func TestDoctorServerEndpointLegacyPortEnvLocalhost(t *testing.T) {
	clearPortEnv(t)
	t.Setenv("BEADS_DOLT_PORT", "45123")
	beadsDir := t.TempDir()
	cfg := &configfile.Config{Backend: configfile.BackendDolt, DoltMode: configfile.DoltModeServer, DoltServerHost: "127.0.0.1"}

	host, port := doctorDialEndpoint(beadsDir, cfg)
	want := dolt.ResolveServerEndpoint(beadsDir, cfg)
	if port != 45123 || port != want.Port || host != want.Host {
		t.Fatalf("doctor endpoint %s:%d, data path %s:%d, want port 45123", host, port, want.Host, want.Port)
	}
}

// A remote tracker with no port: the data path dials the shared-server
// default, so the doctor server check must not report "no port configured".
func TestDoctorServerEndpointRemoteNoPortAgreesWithDataPath(t *testing.T) {
	clearPortEnv(t)
	beadsDir := t.TempDir()
	cfg := &configfile.Config{Backend: configfile.BackendDolt, DoltMode: configfile.DoltModeServer, DoltServerHost: "forgejo-mdp.mdp"}

	host, port := doctorDialEndpoint(beadsDir, cfg)
	want := dolt.ResolveServerEndpoint(beadsDir, cfg)
	if port != doltserver.DefaultSharedServerPort || port != want.Port || host != want.Host {
		t.Fatalf("doctor endpoint %s:%d, data path %s:%d, want port %d",
			host, port, want.Host, want.Port, doltserver.DefaultSharedServerPort)
	}
}

// doctorDialEndpoint is the host and port the doctor server checks dial:
// dolt.ResolveDialEndpoint, the bridge they call (ADR-0005).
func doctorDialEndpoint(beadsDir string, cfg *configfile.Config) (string, int) {
	ep := dolt.ResolveDialEndpoint(beadsDir, cfg)
	return ep.Host, ep.Port
}

// A remote tracker with no port: the doctor dials the shared-server default,
// as the data path does, so its advice after that dial fails must name the
// dialed port and must not tell the user to pin a port (bda-zqw7 /refute
// finding 4; consistent with TestDoltCommandsAdviseAPortForAServerBdDoesNotRun).
// db.invalid (RFC 6761) resolves nowhere, so the dial fails at once.
func TestDoctorRemoteNoPortAdviceNamesTheDialedPort(t *testing.T) {
	clearPortEnv(t)
	tmpDir := t.TempDir()
	beadsDir := filepath.Join(tmpDir, ".beads")
	if err := os.MkdirAll(beadsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := &configfile.Config{Backend: configfile.BackendDolt, DoltMode: configfile.DoltModeServer, DoltDatabase: "testdb", DoltServerHost: "db.invalid"}
	if err := cfg.Save(beadsDir); err != nil {
		t.Fatal(err)
	}
	want := dolt.ResolveServerEndpoint(beadsDir, cfg).Port
	if want != doltserver.DefaultSharedServerPort {
		t.Fatalf("data path port = %d, want the shared-server default %d", want, doltserver.DefaultSharedServerPort)
	}

	checks := RunDoltHealthChecks(tmpDir)
	if len(checks) == 0 || checks[0].Name != "Dolt Connection" {
		t.Fatalf("unexpected checks: %+v", checks)
	}
	conn := checks[0]
	if conn.Status != StatusError {
		t.Fatalf("Dolt Connection = %s (%s), want an error for db.invalid", conn.Status, conn.Message)
	}
	if strings.Contains(conn.Fix, "pin its port") {
		t.Errorf("doctor advises pinning a port after dialing %d:\n%s", want, conn.Fix)
	}
	if !strings.Contains(conn.Fix, fmt.Sprintf("db.invalid %d", want)) {
		t.Errorf("doctor advice does not name the dialed port %d:\n%s", want, conn.Fix)
	}
}
