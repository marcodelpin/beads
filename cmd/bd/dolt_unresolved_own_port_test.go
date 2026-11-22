package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
	"github.com/steveyegge/beads/internal/storage/dolt"
)

// TestDoltTestAndCleanDatabasesRefuseAnUnresolvedOwnServerPort drives bd dolt
// test and bd dolt clean-databases through the binary for a server-mode
// workspace at a host bd runs its server at (127.0.0.1, 0.0.0.0) with no port
// file and no port setting: the server is not running and no port is known.
// The contract is that an unresolved port is refused and nothing is dialled.
// Before bda-zqw7 run 7 unresolvedServerPortAdvice returned "" for bd's own
// host, so both commands dialled 127.0.0.1:0 ("Testing connection to
// 127.0.0.1:0...", "dial tcp 127.0.0.1:0"). Since run 8 bd dolt show is
// driven too, and each command prints one non-repeating message: the headline
// says the server is not running, the advice (the endpoint's,
// doltserver.Endpoint.NoPortAdvice, the store's refusal remedy with bd
// starting its own server) what to do, each line exactly once. Since run 9
// that advice is the store's wording, two lines, the second indented under
// bd dolt show; clean-databases prints it on one line (NoPortMessage).
func TestDoltTestAndCleanDatabasesRefuseAnUnresolvedOwnServerPort(t *testing.T) {
	bd := buildBDForInitTests(t)
	const headline = "Dolt server not running (no port known)"
	const advice = "This command does not start a Dolt server. Run a bd command that can start one, or start it with:"
	const startLine = "  bd dolt start"
	lines := map[string][]string{
		"dolt test":                      {"\u2717 " + headline, "", advice, startLine},
		"dolt show":                      {"  \u2717 " + headline, "  " + advice, "  " + startLine},
		"dolt clean-databases --dry-run": {"Error: " + headline + ". " + advice + " bd dolt start"},
	}
	exitCodes := map[string]int{"dolt test": 1, "dolt show": 0, "dolt clean-databases --dry-run": 1}
	for _, host := range []string{"127.0.0.1", "0.0.0.0", "localhost"} {
		t.Run(host, func(t *testing.T) {
			root, beadsDir, env := externallyManagedStartWorkspace(t, "true")
			env = configureDoltServerHost(t, beadsDir, env, host, false)
			env = append(env, "HOME="+t.TempDir())
			if port := dataPathPortForEnv(t, beadsDir, env); port != 0 {
				t.Fatalf("data path port = %d, want 0 (unresolved) for this fixture", port)
			}
			for name, want := range lines {
				args := strings.Fields(name)
				cmd := exec.Command(bd, args...)
				cmd.Dir = root
				cmd.Env = env
				outBytes, runErr := cmd.CombinedOutput()
				out := string(outBytes)
				if code := exitCodeOf(runErr); code != exitCodes[name] {
					t.Errorf("bd %s exit code = %d, want %d (unchanged):\n%s", name, code, exitCodes[name], out)
				}
				for _, banned := range []string{":0", "Testing connection to", "dial tcp", "cannot reach",
					"No Dolt server port configured", "no Dolt server port configured", "no Dolt server port is known"} {
					if strings.Contains(out, banned) {
						t.Errorf("bd %s contains %q:\n%s", name, banned, out)
					}
				}
				block := strings.Join(want, "\n") + "\n"
				if !strings.Contains(out, block) {
					t.Errorf("bd %s does not print\n%q\ngot:\n%q", name, block, out)
				}
				for _, s := range []string{headline, advice} {
					if n := strings.Count(out, s); n != 1 {
						t.Errorf("bd %s prints %q %d times, want once:\n%s", name, s, n, out)
					}
				}
			}
		})
	}
}

// TestDoltCommandsGiveTheModesAdviceForAnUnresolvedOwnServerPort drives bd
// dolt test, show, clean-databases and bd doctor --perf through the binary
// for a server-mode workspace at bd's own host with no port resolved and
// dolt.auto-start off (in config.yaml and BEADS_DOLT_AUTO_START=0): bd does
// not start that server, so no command offers bd dolt start. Each gives the
// endpoint's advice (doltserver.Endpoint.UnresolvedAdvice), the store's
// refusal remedy for that mode, and keeps its exit code. Before bda-zqw7 run
// 9 all four printed "Start bd's own server for this workspace with: bd dolt
// start".
func TestDoltCommandsGiveTheModesAdviceForAnUnresolvedOwnServerPort(t *testing.T) {
	bd := buildBDForInitTests(t)
	const off = "dolt.auto-start is off, so bd does not start this workspace's Dolt server."
	exitCodes := map[string]int{"dolt test": 1, "dolt show": 0, "dolt clean-databases --dry-run": 1, "doctor --perf": 1}
	for _, host := range []string{"127.0.0.1", "localhost"} {
		t.Run(host, func(t *testing.T) {
			root, beadsDir, env := externallyManagedStartWorkspace(t, "false")
			env = configureDoltServerHost(t, beadsDir, env, host, false)
			env = append(env, "HOME="+t.TempDir())
			if port := dataPathPortForEnv(t, beadsDir, env); port != 0 {
				t.Fatalf("data path port = %d, want 0 (unresolved) for this fixture", port)
			}
			for name, wantCode := range exitCodes {
				cmd := exec.Command(bd, strings.Fields(name)...)
				cmd.Dir = root
				cmd.Env = env
				outBytes, runErr := cmd.CombinedOutput()
				out := string(outBytes)
				if code := exitCodeOf(runErr); code != wantCode {
					t.Errorf("bd %s exit code = %d, want %d (unchanged):\n%s", name, code, wantCode, out)
				}
				if n := strings.Count(out, off); n != 1 {
					t.Errorf("bd %s says %q %d times, want once:\n%s", name, off, n, out)
				}
				for _, banned := range []string{"bd dolt start", ":0", "dial tcp", "auto-start."} {
					if strings.Contains(out, banned) {
						t.Errorf("bd %s contains %q:\n%s", name, banned, out)
					}
				}
			}
		})
	}
}

// exitCodeOf is the exit code of a finished command's error: 0 for nil, -1
// for an error that is not an exit.
func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

// TestUnresolvedServerPortAdviceRefusesEveryHost pins the helper both
// commands consult: port 0 has advice at every host, bd's own included, and
// a resolved port has none.
func TestUnresolvedServerPortAdviceRefusesEveryHost(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "0.0.0.0", "localhost", "::1", "db.invalid"} {
		if unresolvedServerPortAdvice(doltserver.Endpoint{Host: host}) == "" {
			t.Errorf("unresolvedServerPortAdvice(%q, 0) = \"\": the caller dials %s:0", host, host)
		}
		if got := unresolvedServerPortAdvice(doltserver.Endpoint{Host: host, Port: 43211}); got != "" {
			t.Errorf("unresolvedServerPortAdvice(%q, 43211) = %q, want \"\"", host, got)
		}
	}
}

// TestLocalDoltStatusExpectedPortIsTheDataPathPort pins bd dolt status's
// "Expected port" for bd's own server when it is not running: under
// BEADS_TEST_MODE=1 with a port file (rule 3 of productionPortReasons treats
// that port as production) it is the port the data path dials, the
// test-mode stand-in, not the port-file port. Before bda-zqw7 run 7 it
// printed the port-file port while show/test/doctor/the data path used 1.
func TestLocalDoltStatusExpectedPortIsTheDataPathPort(t *testing.T) {
	const filePort = 43211
	for _, testMode := range []string{"1", ""} {
		t.Run("BEADS_TEST_MODE="+testMode, func(t *testing.T) {
			clonePortTestEnv(t)
			t.Setenv("BEADS_TEST_SERVER", "")
			t.Setenv("BEADS_PRODUCTION_PORT", "")
			t.Setenv("BEADS_TEST_MODE", testMode)
			orig := jsonOutput
			defer func() { jsonOutput = orig }()
			jsonOutput = false
			serverDir := filepath.Join(t.TempDir(), ".beads")
			if err := os.MkdirAll(serverDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(serverDir, doltserver.PortFileName), []byte(fmt.Sprint(filePort)), 0o600); err != nil {
				t.Fatal(err)
			}
			want := dolt.ResolveServerEndpoint(serverDir, configfile.DefaultConfig()).Port
			if testMode == "1" && want == filePort {
				t.Fatalf("fixture: the data path dials the port-file port %d under test mode", want)
			}
			if testMode == "" && want != filePort {
				t.Fatalf("fixture: the data path dials %d, want the port-file port %d", want, filePort)
			}
			out := captureStdout(t, func() error {
				renderLocalDoltStatus(nil, serverDir)
				return nil
			})
			if line := fmt.Sprintf("Expected port: %d\n", want); !strings.Contains(out, line) {
				t.Errorf("status does not report the data path's port %d:\n%s", want, out)
			}
		})
	}
}
