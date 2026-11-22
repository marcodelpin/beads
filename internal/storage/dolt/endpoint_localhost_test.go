package dolt

import (
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
)

// The endpoint authority classifies a host with the data path's own
// predicate (ADR-0005): the remote shared-server default applies exactly
// where configfile.BdRunsServerAt is false, as in resolveServerPort, so the
// report matches the dial. Since upstream #7804 that predicate folds case,
// trims blanks and counts 0.0.0.0 as bd's own address, while the IPv6
// loopback is never bd's server (bda-zqw7 forward-port onto 0b58041d7).
func TestServerEndpointDataPathHostClassification(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("BEADS_TEST_MODE", "")
	t.Setenv("BEADS_DOLT_SERVER_PORT", "")
	t.Setenv("BEADS_DOLT_PORT", "")
	t.Setenv("BEADS_DOLT_SERVER_HOST", "")
	t.Setenv("BEADS_DOLT_SERVER_SOCKET", "")
	t.Setenv("BEADS_DOLT_SHARED_SERVER", "")

	cases := []struct {
		host   string
		bdOwns bool
	}{
		{"127.0.0.1", true}, {"localhost", true}, {"LOCALHOST", true}, {" localhost", true}, {"0.0.0.0", true},
		{"::1", false}, {"[::1]", false}, {"127.0.0.2", false}, {"dolt.example.test", false},
	}
	for _, c := range cases {
		if got := configfile.BdRunsServerAt(c.host); got != c.bdOwns {
			t.Fatalf("host %q: BdRunsServerAt %v, want %v (fixture out of date)", c.host, got, c.bdOwns)
		}
		cfg := &configfile.Config{Backend: configfile.BackendDolt, DoltMode: configfile.DoltModeServer, DoltServerHost: c.host}
		ep := ResolveServerEndpoint(t.TempDir(), cfg)
		wantDefault := !c.bdOwns
		if ep.RemoteDefaulted != wantDefault {
			t.Errorf("host %q: remoteDefaulted %v, want %v", c.host, ep.RemoteDefaulted, wantDefault)
		}
		if wantDefault && ep.Port != doltserver.DefaultSharedServerPort {
			t.Errorf("host %q: port %d, want the remote default %d", c.host, ep.Port, doltserver.DefaultSharedServerPort)
		}
		if !wantDefault && ep.Port == doltserver.DefaultSharedServerPort {
			t.Errorf("host %q: port %d is the remote default, want it left to auto-start", c.host, ep.Port)
		}
		if isExternalServerHost(c.host) == c.bdOwns {
			t.Errorf("host %q: isExternalServerHost %v, want %v", c.host, isExternalServerHost(c.host), !c.bdOwns)
		}
	}
}
