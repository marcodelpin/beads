package doltserver

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestEndpointNoPortAdviceFollowsTheMode pins the one advice for an endpoint
// with no port resolved (Endpoint.NoPortAdvice, which bd dolt test, show,
// clean-databases, bd doctor and bd doctor --perf print): the store's refusal
// remedy (UnresolvedPortRemedy) under the endpoint's mode. At bd's own host
// (127.0.0.1, localhost, 0.0.0.0) it offers bd dolt start only when bd starts
// that server; with dolt.auto-start off (BEADS_DOLT_AUTO_START=0) or an
// external server mode (BEADS_DOLT_SERVER_MODE=1) it says whatever manages
// the server must publish its port again, and never bd dolt start. Elsewhere
// it is the pin-the-port advice in every mode. Before bda-zqw7 run 9 the own-host advice was one mode-blind
// constant ("Start bd's own server ... bd dolt start").
func TestEndpointNoPortAdviceFollowsTheMode(t *testing.T) {
	const off = "dolt.auto-start is off, so bd does not start this workspace's Dolt server.\n"
	const external = "This workspace's Dolt server is externally managed, so bd does not start it.\n"
	for _, tc := range []struct {
		name      string
		autoStart string
		mode      string
		want      string // the advice's first line at bd's own host
	}{
		{name: "auto-start on", want: "This command does not start a Dolt server."},
		{name: "auto-start off", autoStart: "0", want: off},
		{name: "external mode", mode: "1", want: external},
	} {
		t.Run(tc.name, func(t *testing.T) {
			namedPortRefusalEnv(t)
			t.Setenv("BEADS_DOLT_AUTO_START", tc.autoStart)
			t.Setenv("BEADS_DOLT_SERVER_MODE", tc.mode)
			dir := namedPortServerWorkspace(t, 0)
			for _, host := range []string{"127.0.0.1", "localhost", "0.0.0.0"} {
				ep := ResolveEndpoint(dir, nil)
				ep.Host = host
				if ep.Port != 0 {
					t.Fatalf("fixture: port %d resolved, want none", ep.Port)
				}
				got := ep.NoPortAdvice()
				if !strings.HasPrefix(got, tc.want) {
					t.Errorf("NoPortAdvice(host %q) = %q, want it to start %q", host, got, tc.want)
				}
				if starts := strings.Contains(got, "bd dolt start"); starts != (tc.name == "auto-start on") {
					t.Errorf("NoPortAdvice(host %q) offers bd dolt start = %v under %s: %q", host, starts, tc.name, got)
				}
				if got != ep.UnresolvedAdvice() {
					t.Errorf("NoPortAdvice(host %q) = %q, UnresolvedAdvice = %q: two wordings", host, got, ep.UnresolvedAdvice())
				}
				// One message, no idea said twice: the headline says the
				// server is not running, the advice says what to do.
				if strings.Contains(got, "not running") || strings.Contains(got, "no Dolt server port") {
					t.Errorf("NoPortAdvice(host %q) repeats the headline: %q", host, got)
				}
				if h := UnresolvedPortHeadline(host); h != "Dolt server not running (no port known)" {
					t.Errorf("UnresolvedPortHeadline(%q) = %q", host, h)
				}
				oneLine := strings.ReplaceAll(strings.ReplaceAll(got, "\n  ", " "), "\n", " ")
				if want := "Dolt server not running (no port known). " + oneLine; ep.NoPortMessage() != want {
					t.Errorf("NoPortMessage(host %q) = %q, want %q", host, ep.NoPortMessage(), want)
				}
				if UnresolvedPortAdvice(host) != "" {
					t.Errorf("UnresolvedPortAdvice(%q) = %q, want \"\" (the endpoint words bd's own host)", host, UnresolvedPortAdvice(host))
				}
			}
			for _, host := range []string{"::1", "db.example.com"} {
				ep := ResolveEndpoint(dir, nil)
				ep.Host = host
				if got := ep.NoPortAdvice(); got != UnresolvedPortAdvice(host) {
					t.Errorf("NoPortAdvice(host %q) = %q, want the pin-the-port advice %q", host, got, UnresolvedPortAdvice(host))
				}
				if h := UnresolvedPortHeadline(host); h != "No Dolt server port configured" {
					t.Errorf("UnresolvedPortHeadline(%q) = %q, want the remote-host headline unchanged", host, h)
				}
				if want := "no Dolt server port configured; " + UnresolvedPortAdvice(host); ep.NoPortMessage() != want {
					t.Errorf("NoPortMessage(host %q) = %q, want %q", host, ep.NoPortMessage(), want)
				}
			}
		})
	}
}

// TestProbeSQLServerRefusesPortZero pins the dial authority: a TCP probe of
// port 0, which names no server, is refused with ErrUnresolvedPort and nothing
// is dialled, whichever caller forgot to check the port first.
func TestProbeSQLServerRefusesPortZero(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0", "db.invalid:0"} {
		_, err := ProbeSQLServer("tcp", addr, 50*time.Millisecond)
		if !errors.Is(err, ErrUnresolvedPort) {
			t.Errorf("ProbeSQLServer(tcp, %q) = %v, want ErrUnresolvedPort (no dial)", addr, err)
		}
	}
}
