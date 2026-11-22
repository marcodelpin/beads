package dolt

import (
	"os"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
)

// ServerEndpoint is the address a store opened on a workspace dials: a Unix
// socket when Socket is set (Host/Port are then only the TCP fallback),
// otherwise Host:Port.
type ServerEndpoint struct {
	Host   string
	Port   int
	Socket string
	// RemoteDefaulted is true when no port was configured for a remote host
	// and the shared-server default was applied.
	RemoteDefaulted bool
}

// ApplyMetadataServerEndpoint fills the endpoint fields the workspace
// metadata names (host, resolved port with its source, socket). The CLI store
// open (resolveDoltServerConnection) and ResolveServerEndpoint both call it,
// so they start from the same fields.
func ApplyMetadataServerEndpoint(beadsDir string, fileCfg *configfile.Config, cfg *Config) {
	cfg.ServerHost = fileCfg.GetDoltServerHost()
	// Port 0 is fine here: auto-start or the endpoint defaults resolve it.
	// ApplyResolvedServerPort carries the source along with the port, so a
	// port-file value is not mistaken for a caller assertion.
	ApplyResolvedServerPort(beadsDir, cfg)
	cfg.ServerSocket = fileCfg.GetDoltServerSocket()
}

// ResolveServerEndpoint is the ONE authority for the Dolt server endpoint of
// beadsDir (ADR-0005): the metadata fields plus the same defaults dolt.New
// applies (env and legacy BEADS_DOLT_PORT, the doltserver chain, the remote
// default only for a non-local host with no socket, the BEADS_TEST_MODE
// guard). dolt.New dials it. A consumer that also needs the credentials,
// user and mode reads ResolveDialEndpoint, which applies the same port rule
// and the same production-port guard, so a report cannot name a port the
// data path refuses; for an unresolved port it answers 0 (refused by the
// consumer) where this answers New's test-mode stand-in 1. It prints nothing and runs no credential command.
func ResolveServerEndpoint(beadsDir string, fileCfg *configfile.Config) ServerEndpoint {
	cfg := &Config{BeadsDir: beadsDir}
	ApplyMetadataServerEndpoint(beadsDir, fileCfg, cfg)
	defaulted := applyServerEndpointDefaults(cfg)
	return ServerEndpoint{
		Host:            cfg.ServerHost,
		Port:            cfg.ServerPort,
		Socket:          cfg.ServerSocket,
		RemoteDefaulted: defaulted,
	}
}

// ApplyServerEndpointDefaults applies the endpoint defaults dolt.New applies
// to a Config the caller filled from the metadata, so a consumer that builds
// its own Config (bd serve) dials what the CLI store dials (bda-zqw7).
func ApplyServerEndpointDefaults(cfg *Config) (remoteDefaulted bool) {
	return applyServerEndpointDefaults(cfg)
}

// applyServerEndpointDefaults fills the server endpoint fields (socket, host,
// port) of cfg exactly as applyConfigDefaults does for every store open: the
// socket and host env defaults, the store's port rule (resolveServerPort,
// the body of ResolveServerPort) and New's BEADS_TEST_MODE guard
// (applyTestModePortGuard). applyConfigDefaults calls it, so
// ResolveServerEndpoint reports what the data path dials (bda-zqw7,
// ADR-0005). It reports whether the remote shared-server default was
// applied; it prints nothing, the caller decides whether to announce it.
func applyServerEndpointDefaults(cfg *Config) (remoteDefaulted bool) {
	if cfg.ServerSocket == "" {
		cfg.ServerSocket = os.Getenv("BEADS_DOLT_SERVER_SOCKET")
	}
	if cfg.ServerHost == "" {
		// Host resolution: BEADS_DOLT_SERVER_HOST env > default 127.0.0.1.
		if h := os.Getenv("BEADS_DOLT_SERVER_HOST"); h != "" {
			cfg.ServerHost = h
		} else {
			cfg.ServerHost = "127.0.0.1"
		}
	}
	remoteDefaulted = resolveServerPort(cfg)
	applyTestModePortGuard(cfg)
	return remoteDefaulted
}

// ResolveDialEndpoint is doltserver.ResolveEndpoint (host, socket, user,
// password, mode) at the port the endpoint authority resolves (ADR-0005):
// the store's port rule (resolveServerPort) applied to the port
// doltserver.ResolveEndpoint resolved, the remote shared-server default
// included, then the production half of New's BEADS_TEST_MODE guard
// (applyTestModeProductionPortGuard), so its port is ResolveServerEndpoint's
// except for an unresolved port: there it answers 0 where New substitutes
// the dead port 1, and the consumer refuses or falls back without dialing
// (bda-zqw7 run 5). bd doctor, bd context and bd dolt
// show/status/test/clean-databases report or dial the server through it
// instead of doltserver.ResolveEndpoint, so under test mode the port they
// report or dial is never a production port the data path refuses (bda-zqw7
// /refute P1). bd bootstrap's fresh-clone port, which predicts metadata not
// written yet, applies the same guard through TestModeDialPort (bda-vngi);
// bd init's DOLT_CLONE dial refuses one through TestModeRefusesPort; the
// local status "expected port" applies New's guard through
// TestModeStorePort; init's beads_global port is the store's own
// (ApplyServerEndpointDefaults) (bda-zqw7 run 7). NOT routed through it, and
// unguarded under test mode (bda-digh): bd init's clone endpoint
// (initCloneEndpoint, doltserver.ResolveEndpoint at its own port) and its
// clone-mode probes (initCloneSocketDead, initCloneServerOthersRun via
// initCloneProbe), and initStartOwnServer's endpoint and TCP probe
// (doltserver.ResolveEndpoint). It prints nothing. fileCfg nil loads
// beadsDir's metadata, as doltserver.ResolveEndpoint does.
func ResolveDialEndpoint(beadsDir string, fileCfg *configfile.Config) doltserver.Endpoint {
	ep, _ := ResolveDialEndpointDefaulted(beadsDir, fileCfg)
	return ep
}

// ResolveDialEndpointDefaulted is ResolveDialEndpoint, and also reports
// whether the remote shared-server default supplied the port (never in test
// mode), so a caller can announce it without a port rule of its own.
func ResolveDialEndpointDefaulted(beadsDir string, fileCfg *configfile.Config) (doltserver.Endpoint, bool) {
	ep := doltserver.ResolveEndpoint(beadsDir, fileCfg)
	cfg := &Config{
		BeadsDir:               beadsDir,
		ServerHost:             ep.Host,
		ServerSocket:           ep.Socket,
		ServerPort:             ep.Port,
		ServerPortSource:       ep.PortSource,
		ServerPortSharedServer: ep.PortSharedServer,
	}
	if cfg.ServerSocket == "" {
		cfg.ServerSocket = os.Getenv("BEADS_DOLT_SERVER_SOCKET")
	}
	if cfg.ServerHost == "" {
		cfg.ServerHost = os.Getenv("BEADS_DOLT_SERVER_HOST")
	}
	defaulted := resolveServerPort(cfg)
	applyTestModeProductionPortGuard(cfg)
	if cfg.ServerPort != ep.Port {
		ep = ep.AtPort(cfg.ServerPort, cfg.ServerPortSource)
	}
	return ep, defaulted
}
