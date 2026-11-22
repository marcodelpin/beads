//go:build cgo

package main

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/steveyegge/beads/internal/doltserver"
	"github.com/steveyegge/beads/internal/storage/dolt"
)

// initStoreDialsPort is the port dolt.New itself resolves for storeCfg, read
// back from New rather than recomputed: New applies its config defaults (the
// store's port rule and the BEADS_TEST_MODE guard) to the Config it is handed
// and then, for a test-named database with BEADS_TEST_SERVER unset, refuses
// before any dial (its database-name firewall). The Config is a copy, so
// storeCfg is left as init built it. Before bda-zqw7 run 8 this oracle was a
// copy of initSharedGlobalPort, so comparing the two could not fail.
func initStoreDialsPort(t *testing.T, storeCfg *dolt.Config) int {
	t.Helper()
	t.Setenv("BEADS_TEST_SERVER", "")
	c := *storeCfg
	c.Path = filepath.Join(t.TempDir(), "dolt")
	c.Database = "testdb_init_shared_global_oracle"
	c.AutoStart = false
	store, err := dolt.New(context.Background(), &c)
	if store != nil {
		_ = store.Close()
		t.Fatal("oracle: dolt.New opened a store; it must refuse the test-named database before any dial")
	}
	if err == nil || !strings.Contains(err.Error(), "refusing to connect test database") {
		t.Fatalf("oracle: dolt.New did not stop at its database-name firewall: %v", err)
	}
	return c.ServerPort
}

// initSharedGlobalPortCases are the configurations where the port bd init
// once handed EnsureGlobalDatabase (initStoreServerPort's, or 3308) is not
// the port its store dials: --server-port N, a legacy BEADS_DOLT_PORT, and
// BEADS_TEST_MODE=1 with a production port in the env or the flag. never is a
// port that must not be the answer (the production port under test mode).
var initSharedGlobalPortCases = []struct {
	name     string
	setup    func(t *testing.T)
	flagPort int
	want     int // 0: only "the store's port"
	never    int
}{
	{name: "--server-port N", flagPort: 42005, want: 42005},
	{name: "legacy BEADS_DOLT_PORT", setup: func(t *testing.T) {
		t.Setenv("BEADS_DOLT_PORT", "42006")
	}, want: 42006},
	{name: "test mode env 3307", setup: func(t *testing.T) {
		t.Setenv("BEADS_TEST_MODE", "1")
		t.Setenv("BEADS_DOLT_SERVER_PORT", strconv.Itoa(dolt.DefaultSQLPort))
	}, want: 1, never: dolt.DefaultSQLPort},
	{name: "test mode --server-port 3307", flagPort: dolt.DefaultSQLPort, setup: func(t *testing.T) {
		t.Setenv("BEADS_TEST_MODE", "1")
	}, want: 1, never: dolt.DefaultSQLPort},
	{name: "plain shared mode", want: doltserver.DefaultSharedServerPort},
}

// initSharedGlobalStoreConfig is the store config bd init builds (init.go
// doltCfg) for a shared-server workspace at host, with --server-port
// flagPort when it is not 0, under the case's environment.
func initSharedGlobalStoreConfig(t *testing.T, setup func(t *testing.T), host string, flagPort int) *dolt.Config {
	t.Helper()
	clonePortTestEnv(t)
	t.Setenv("BEADS_TEST_MODE", "")
	t.Setenv("BEADS_TEST_SERVER", "")
	t.Setenv("BEADS_PRODUCTION_PORT", "")
	t.Setenv("BEADS_DOLT_SHARED_SERVER", "1")
	if setup != nil {
		setup(t)
	}
	beadsDir := filepath.Join(t.TempDir(), ".beads")
	writeClonePortFile(t, filepath.Join(beadsDir, "config.yaml"), "# Beads Config\n")
	loadClonePortConfig(t, beadsDir)
	storeCfg := initStorePortConfig(beadsDir, host)
	if flagPort != 0 {
		storeCfg.ServerPort = flagPort
		storeCfg.ServerPortSource = doltserver.PortSourceCallerExplicit
		storeCfg.ServerPortSharedServer = false
	}
	return storeCfg
}

// TestInitSharedGlobalPortIsTheStorePort pins the port bd init hands
// doltserver.EnsureGlobalDatabase (CREATE DATABASE beads_global) in
// shared-server mode: the port init's store dials, as dolt.New resolves it
// (initStoreDialsPort). Before bda-zqw7 run 7 it was initStoreServerPort's
// port, which is not the store's with --server-port N (the flag is set on the
// store config only, so beads_global went to 3308), with a legacy
// BEADS_DOLT_PORT, and under BEADS_TEST_MODE=1 with BEADS_DOLT_SERVER_PORT=3307
// (beads_global went to the production 3307 while the store dials 1). Nothing
// dials here: the host is db.invalid and New stops at its firewall.
func TestInitSharedGlobalPortIsTheStorePort(t *testing.T) {
	const host = "db.invalid"
	for _, tc := range initSharedGlobalPortCases {
		t.Run(tc.name, func(t *testing.T) {
			storeCfg := initSharedGlobalStoreConfig(t, tc.setup, host, tc.flagPort)
			got := initSharedGlobalPort(storeCfg)
			store := initStoreDialsPort(t, storeCfg)
			if got != store {
				t.Errorf("EnsureGlobalDatabase gets port %d, init's store (dolt.New) dials %d", got, store)
			}
			if tc.want != 0 && got != tc.want {
				t.Errorf("EnsureGlobalDatabase gets port %d, want %d", got, tc.want)
			}
			if tc.never != 0 && got == tc.never {
				t.Errorf("EnsureGlobalDatabase gets the production port %d under BEADS_TEST_MODE=1", got)
			}
		})
	}
}

// TestInitEnsureSharedGlobalDatabaseDialsTheStorePort goes through bd init's
// call site (initEnsureSharedGlobalDatabase, run from init's shared-server
// branch) with the dial stubbed: the endpoint beads_global is created on is
// --server-host's host, the port dolt.New dials for init's store config, and
// --server-user's user. Reverting the call site's port line to the pre-run-7
// formula (the config's port, else 3308) turns this test red.
func TestInitEnsureSharedGlobalDatabaseDialsTheStorePort(t *testing.T) {
	const host, user = "db.invalid", "init_user"
	for _, tc := range initSharedGlobalPortCases {
		t.Run(tc.name, func(t *testing.T) {
			storeCfg := initSharedGlobalStoreConfig(t, tc.setup, host, tc.flagPort)
			storeCfg.ServerHost = host
			want := initStoreDialsPort(t, storeCfg)
			type call struct {
				host, user string
				port       int
			}
			var calls []call
			orig := initEnsureGlobalDatabase
			initEnsureGlobalDatabase = func(h string, p int, u, _ string) error {
				calls = append(calls, call{h, u, p})
				return nil
			}
			t.Cleanup(func() { initEnsureGlobalDatabase = orig })

			if err := initEnsureSharedGlobalDatabase(storeCfg, host, user); err != nil {
				t.Fatal(err)
			}
			if len(calls) != 1 {
				t.Fatalf("EnsureGlobalDatabase called %d times, want 1", len(calls))
			}
			if got := calls[0]; got != (call{host, user, want}) {
				t.Errorf("EnsureGlobalDatabase(%s, %d, %s), want (%s, %d, %s): the store dials port %d",
					got.host, got.port, got.user, host, want, user, want)
			}
			if tc.never != 0 && calls[0].port == tc.never {
				t.Errorf("EnsureGlobalDatabase dials the production port %d under BEADS_TEST_MODE=1", tc.never)
			}
		})
	}
}
