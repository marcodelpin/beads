package main

import (
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
)

// TestCmdBDLocalHostHelperKeepsBaseSet pins the two host routes bda-zqw7
// must not move (ADR-0005: a reporting fix does not change routing). The
// cmd/bd isLocalHost helper the original branch kept is gone upstream; on
// fork main 0b58041d7 bd dolt status routes by configfile.BdRunsServerAt
// (the IPv6 loopback is never bd's server, so it takes the SQL probe path)
// and the init remote-host guard by configfile.IsLocalHostString (the IPv6
// loopback is this machine, so no remote-host conflict). Both fold case and
// surrounding space.
func TestCmdBDLocalHostHelperKeepsBaseSet(t *testing.T) {
	t.Setenv("BEADS_DOLT_SERVER_HOST", "")
	tests := []struct {
		host         string
		wantExternal bool // bd dolt status takes the SQL probe path, not the PID file
		wantConflict bool // bd init refuses a remote host with a local-only flag
	}{
		{"[::1]", true, false},
		{"LOCALHOST", false, false},
		{" localhost", false, false},
		{"dolt.example.test", true, true},
	}
	for _, tc := range tests {
		t.Run(tc.host, func(t *testing.T) {
			cfg := &configfile.Config{
				Backend:        "dolt",
				DoltMode:       "server",
				DoltServerHost: tc.host,
				DoltServerPort: 4410,
			}
			if got := shouldUseExternalDoltStatus(cfg, false, false); got != tc.wantExternal {
				t.Errorf("shouldUseExternalDoltStatus(host=%q) = %v, want %v", tc.host, got, tc.wantExternal)
			}
			conflict := detectInitRemoteHostConflict(tc.host, "", "4410", "")
			if gotConflict := conflict != nil; gotConflict != tc.wantConflict {
				t.Errorf("detectInitRemoteHostConflict(host=%q) conflict = %v, want %v", tc.host, gotConflict, tc.wantConflict)
			}
		})
	}
}
