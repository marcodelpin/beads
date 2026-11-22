package fs

import (
	"context"
	"os"
	"path/filepath"

	"github.com/steveyegge/beads/internal/beads"
	"github.com/steveyegge/beads/internal/config"
	"github.com/steveyegge/beads/internal/configfile"
	"github.com/steveyegge/beads/internal/doltserver"
	"github.com/steveyegge/beads/internal/storage/dolt"
	"github.com/steveyegge/beads/internal/storage/domain"
)

func NewContextRepository(fsRepo domain.BeadsDirFSRepository) domain.ContextRepository {
	return &contextRepositoryImpl{fsRepo: fsRepo}
}

type contextRepositoryImpl struct {
	fsRepo domain.BeadsDirFSRepository
}

var _ domain.ContextRepository = (*contextRepositoryImpl)(nil)

func (r *contextRepositoryImpl) beadsDir(ctx context.Context) string {
	return r.fsRepo.ResolveBeadsDirPath(ctx).BeadsDir
}

// RepoContext resolves the workspace paths behind `bd context`'s proxied
// route. It tolerates the absence of a git repository for the same reason the
// direct route does: this provider only reads config files, and a workspace
// outside git is a supported degraded state, not a failure (GH#4772).
func (r *contextRepositoryImpl) RepoContext(ctx context.Context) (domain.RepoPaths, error) {
	rc, err := beads.GetRepoContextAllowingNoGit()
	if err != nil {
		return domain.RepoPaths{}, err
	}
	return domain.RepoPaths{
		BeadsDir:     rc.BeadsDir,
		RepoRoot:     rc.RepoRoot,
		CWDRepoRoot:  rc.CWDRepoRoot,
		IsRedirected: rc.IsRedirected,
		IsWorktree:   rc.IsWorktree,
	}, nil
}

func (r *contextRepositoryImpl) Role(ctx context.Context) (string, bool, error) {
	rc, err := beads.GetRepoContextAllowingNoGit()
	if err != nil {
		return "", false, err
	}
	// Outside a git repo rc.Role() still answers: an explicit BEADS_DIR
	// resolves to Contributor directly, and otherwise `git config --get
	// beads.role` reads the global and system files, which are readable with
	// no repository. It reports "not configured" only when none of those
	// carry a role — it does not fail the command either way.
	role, ok := rc.Role()
	return string(role), ok, nil
}

func (r *contextRepositoryImpl) beadsConfig(ctx context.Context) *configfile.Config {
	cfg, err := r.fsRepo.ReadBeadsConfig(ctx)
	if err != nil || cfg == nil {
		cfg = configfile.DefaultConfig()
	}
	return cfg
}

func (r *contextRepositoryImpl) BackendConfig(ctx context.Context) (domain.BackendConfig, error) {
	cfg := r.beadsConfig(ctx)
	serverHost := cfg.GetDoltServerHost()
	if cfg.IsDoltServerMode() {
		// The host the data path dials (env and 127.0.0.1 defaults applied),
		// as the direct route of bd context reports it (bda-zqw7, ADR-0005).
		serverHost = dolt.ResolveServerEndpoint(r.beadsDir(ctx), cfg).Host
	}
	return domain.BackendConfig{
		Backend:             cfg.GetBackend(),
		DoltMode:            cfg.GetDoltMode(),
		Database:            cfg.GetDoltDatabase(),
		ProjectID:           cfg.ProjectID,
		ServerHost:          serverHost,
		DataDir:             cfg.GetDoltDataDir(),
		IsServerMode:        cfg.IsDoltServerMode(),
		IsProxiedServerMode: cfg.IsDoltProxiedServerMode(),
	}, nil
}

// ServerPort is the port the store dials (doltserver.ResolveEndpoint), the
// legacy BEADS_DOLT_PORT included, as bd context's direct route resolves it.
func (r *contextRepositoryImpl) ServerPort(ctx context.Context) (int, error) {
	// The one endpoint authority (ADR-0005): the port the data path dials,
	// remote shared-server default included, as the direct route reports it.
	return dolt.ResolveDialEndpoint(r.beadsDir(ctx), r.beadsConfig(ctx)).Port, nil
}

func (r *contextRepositoryImpl) ProxiedServerRoot(ctx context.Context) (string, error) {
	beadsDir := r.beadsDir(ctx)
	if p := envOrAbsJoin("BEADS_PROXIED_SERVER_ROOT_PATH", beadsDir); p != "" {
		return p, nil
	}
	info, err := r.fsRepo.ReadProxiedServerClientInfo(ctx)
	if err != nil {
		return "", err
	}
	if p := info.ResolvedRootPath(beadsDir); p != "" {
		return p, nil
	}
	return doltserver.ResolveDoltDir(beadsDir), nil
}

func (r *contextRepositoryImpl) SyncRemote(ctx context.Context) (string, error) {
	beadsDir := r.beadsDir(ctx)
	if v := config.GetStringFromDir(beadsDir, "sync.remote"); v != "" {
		return v, nil
	}
	return config.GetStringFromDir(beadsDir, "sync.git-remote"), nil
}

func envOrAbsJoin(envName, beadsDir string) string {
	p := os.Getenv(envName)
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(beadsDir, p)
}
