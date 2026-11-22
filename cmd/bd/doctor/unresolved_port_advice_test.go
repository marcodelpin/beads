package doctor

import (
	"strings"
	"testing"

	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/storage/dolt"
)

// TestDoctorNoPortAdviceIsTheEndpointsInEveryMode pins bd doctor's advice for
// a server-mode workspace at bd's own host with no port resolved: plain bd
// doctor's connection (openDoltDB), bd doctor --server and bd doctor --perf
// all give the endpoint's own advice (doltserver.Endpoint.NoPortAdvice),
// the store's refusal remedy, which follows the mode. Before bda-zqw7 run 9
// plain doctor and --server said "run any bd command to auto-start" while
// --perf said "bd dolt start", and with dolt.auto-start off all three still
// offered a start bd will not make.
func TestDoctorNoPortAdviceIsTheEndpointsInEveryMode(t *testing.T) {
	for _, tc := range []struct {
		name      string
		autoStart string
		banned    []string
	}{
		{name: "auto-start on", banned: []string{"auto-start."}},
		{name: "auto-start off", autoStart: "0", banned: []string{"auto-start.", "bd dolt start"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, beadsDir := doctorEndpointWorkspace(t)
			t.Setenv("BEADS_DOLT_AUTO_START", tc.autoStart)
			cfg, err := configfile.Load(beadsDir)
			if err != nil || cfg == nil {
				t.Fatalf("load metadata: %v", err)
			}
			ep := dolt.ResolveDialEndpoint(beadsDir, cfg)
			if ep.Port != 0 {
				t.Fatalf("fixture: port %d resolved, want none", ep.Port)
			}
			want := ep.UnresolvedAdvice()
			if want == "" {
				t.Fatal("fixture: the endpoint has no advice")
			}
			reports := doctorEndpointReports(t, repo, beadsDir)
			_, perfErr := RunDoltPerformanceDiagnostics(repo, false)
			if perfErr == nil {
				t.Fatal("bd doctor --perf succeeded with no port resolved")
			}
			reports["bd doctor --perf"] = perfErr.Error()
			// The connection's error and the --server check's message are one
			// line (Endpoint.NoPortMessage): the same words, the advice's line
			// breaks folded.
			wants := map[string]string{
				"Dolt Connection (openDoltDB)": ep.NoPortMessage(),
				"bd doctor --server":           ep.NoPortMessage(),
				"bd doctor --perf":             want,
			}
			for name, want := range wants {
				report := reports[name]
				if !strings.Contains(report, want) {
					t.Errorf("%s does not give the endpoint's advice %q:\n%s", name, want, report)
				}
				for _, banned := range tc.banned {
					if strings.Contains(report, banned) {
						t.Errorf("%s contains %q:\n%s", name, banned, report)
					}
				}
			}
		})
	}
}
