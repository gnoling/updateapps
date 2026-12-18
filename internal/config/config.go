// Package config loads settings shared by the CLI and GUI front ends.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/gnoling/updateapps/internal/def"
	"github.com/gnoling/updateapps/internal/desktop"
)

const DefaultJobs = 12

// DefaultRepository is used when the config has no repositories: key at all.
// It's opt-in, so a fresh install doesn't start installing a hundred apps;
// `repositories: []` means none.
var DefaultRepository = Repository{
	Name:    "main",
	URL:     "https://github.com/gnoling/updateapps-definitions",
	Default: "disabled",
}

// Repository is one source of definitions, stored in <definitions>/<name>/
// unless Path is set.
type Repository struct {
	Name string `yaml:"name"`
	// URL is fetched by `repos pull`: a GitHub, Forgejo/Gitea or GitLab
	// repository, or a direct .tar.gz/.zip link. Without one the folder is the
	// user's.
	URL    string `yaml:"url"`
	Branch string `yaml:"branch"` // default: the host's default branch (main elsewhere)
	// TokenFile holds an access token sent to URL's host, for private
	// repositories off GitHub. A file, so the config holds no secret.
	TokenFile string `yaml:"token_file"`
	// Path relocates a user-managed repository (a git checkout, say). Never
	// written to.
	Path string `yaml:"path"`
	// Default "disabled" makes the repository opt-in through the enabled:
	// list.
	Default string `yaml:"default"`
	// Trusted allows shell commands, root installs and writes outside the apps
	// directories. Never implied.
	Trusted bool `yaml:"trusted"`
}

type Config struct {
	AppDir      string `yaml:"appdir"`
	AppImageDir string `yaml:"appimagedir"`
	// Repositories are read in order; a later one wins when ids collide.
	Repositories []Repository `yaml:"repositories"`
	// Enabled and Disabled (id or repo/id) override the repository default and
	// the definition's own enabled: field.
	Enabled  []string `yaml:"enabled"`
	Disabled []string `yaml:"disabled"`
	// AutoPull refreshes url: repositories at the start of every update.
	AutoPull bool `yaml:"auto_pull"`
	// Definitions holds one subfolder per repository. Default: apps.d beside
	// the config.
	Definitions string `yaml:"definitions"`
	// DefsOverride (--defs) replaces the repositories with one flat, trusted
	// folder.
	DefsOverride string `yaml:"-"`
	State        string `yaml:"state"`
	Jobs         int    `yaml:"jobs"`
	GitHubToken  string `yaml:"github_token"`
	// Privilege is how system packages (deb) get root: auto, sudo, pkexec, none.
	Privilege string `yaml:"privilege"`
	// FlatpakScope is the default for flatpak installs: user or system.
	FlatpakScope string `yaml:"flatpak_scope"`
	// DesktopIntegration gives installed apps a launcher in the applications
	// menu, except where the user has made their own.
	DesktopIntegration bool `yaml:"desktop_integration"`
	// DesktopCategories replaces a launcher's Categories by the definition's
	// id or category: for menus organised some other way than freedesktop's.
	DesktopCategories map[string]string `yaml:"desktop_categories"`
	// DesktopMenus adds folders to the applications menu, each for the
	// definitions of one category:.
	DesktopMenus map[string]desktop.Menu `yaml:"desktop_menus"`
	// CheckInterval makes the GUI check for updates this often and notify:
	// a duration like 6h, or empty/0/off for never. The CLI ignores it.
	CheckInterval string        `yaml:"check_interval"`
	CheckEvery    time.Duration `yaml:"-"` // CheckInterval parsed
	// CheckOnStart makes the GUI check everything when it starts.
	CheckOnStart bool `yaml:"check_on_start"`
	// SourceDir holds the work trees of apps built from source, one per id.
	// Default: .src under appdir.
	SourceDir string `yaml:"source_dir"`
	// CleanBuilds removes untracked files from a work tree before each
	// build, so it starts from scratch; off keeps build directories for
	// incremental builds. A definition's install.clean wins.
	CleanBuilds bool `yaml:"clean_builds"`

	// Set from the environment (bash compatibility) or flags, never the file.
	Force   bool   `yaml:"-"`
	Verbose int    `yaml:"-"`
	Path    string `yaml:"-"`
}

// menuKeyChars are the ones freedesktop allows in a category name.
const menuKeyChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-"

// DefaultPath is where the config lives when --config isn't given.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "updateapps", "config.yaml")
}

// Load reads path (a missing file means defaults), then applies environment
// overrides. Flags are the caller's job.
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultPath()
	}
	c := &Config{Path: path}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(c); err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}

	home, _ := os.UserHomeDir()
	if c.AppDir == "" {
		c.AppDir = filepath.Join(home, "apps")
	}
	if c.Definitions == "" {
		c.Definitions = filepath.Join(filepath.Dir(path), "apps.d")
	}
	if c.Repositories == nil {
		c.Repositories = []Repository{DefaultRepository}
	}
	if c.State == "" {
		c.State = filepath.Join(stateDir(home), "updateapps", "state.json")
	}
	if c.Jobs == 0 {
		c.Jobs = DefaultJobs
	}
	if c.Privilege == "" {
		c.Privilege = "auto"
	}
	if c.FlatpakScope == "" {
		c.FlatpakScope = "user"
	}

	if v := os.Getenv("APPDIR"); v != "" {
		c.AppDir = v
	}
	if v := os.Getenv("APPIMAGEDIR"); v != "" {
		c.AppImageDir = v
	}
	if v := os.Getenv("MAXJOBS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, fmt.Errorf("MAXJOBS=%q is not a number", v)
		}
		c.Jobs = n
	}
	if v := os.Getenv("FORCE"); v != "" && v != "0" {
		c.Force = true
	}
	if v := os.Getenv("VERBOSE"); v != "" {
		c.Verbose, _ = strconv.Atoi(v)
	}

	// Default after the env pass so APPDIR=/x alone moves appimages with it.
	if c.AppImageDir == "" {
		c.AppImageDir = filepath.Join(c.AppDir, "appimages")
	}
	for _, p := range []*string{&c.AppDir, &c.AppImageDir, &c.Definitions, &c.State, &c.SourceDir} {
		*p = expandHome(*p, home)
	}
	if c.SourceDir == "" {
		c.SourceDir = filepath.Join(c.AppDir, ".src")
	}
	seen := map[string]bool{}
	for i := range c.Repositories {
		r := &c.Repositories[i]
		r.Path = expandHome(r.Path, home)
		r.TokenFile = expandHome(r.TokenFile, home)
		switch {
		case r.Name == "" || strings.ContainsAny(r.Name, `/\ `) || strings.HasPrefix(r.Name, "."):
			return nil, fmt.Errorf("repositories[%d]: name %q must be a simple word (it names a folder and prefixes ids)", i, r.Name)
		case seen[r.Name]:
			return nil, fmt.Errorf("repositories: two are named %q", r.Name)
		case r.URL != "" && r.Path != "":
			return nil, fmt.Errorf("repository %s: set url or path, not both", r.Name)
		case r.TokenFile != "" && !strings.HasPrefix(strings.ToLower(r.URL), "https://"):
			return nil, fmt.Errorf("repository %s: token_file needs an https:// url", r.Name)
		case r.Default != "" && r.Default != "enabled" && r.Default != "disabled":
			return nil, fmt.Errorf("repository %s: default must be enabled or disabled", r.Name)
		}
		seen[r.Name] = true
	}
	for key, m := range c.DesktopMenus {
		if key == "" || strings.IndexFunc(key, func(r rune) bool { return !strings.ContainsRune(menuKeyChars, r) }) >= 0 {
			return nil, fmt.Errorf("desktop_menus: %q must be a definition category of letters, digits and dashes", key)
		}
		if strings.TrimSpace(m.Name) == "" {
			return nil, fmt.Errorf("desktop_menus: %s needs a name", key)
		}
		m.Icon = expandHome(m.Icon, home)
		c.DesktopMenus[key] = m
	}
	switch c.Privilege {
	case "auto", "sudo", "pkexec", "none":
	default:
		return nil, fmt.Errorf("privilege must be auto, sudo, pkexec or none (got %q)", c.Privilege)
	}
	if c.FlatpakScope != "user" && c.FlatpakScope != "system" {
		return nil, fmt.Errorf("flatpak_scope must be user or system (got %q)", c.FlatpakScope)
	}
	if c.Jobs < 1 {
		return nil, fmt.Errorf("jobs must be at least 1 (got %d)", c.Jobs)
	}
	switch strings.TrimSpace(c.CheckInterval) {
	case "", "0", "off", "never":
	default:
		d, err := time.ParseDuration(strings.TrimSpace(c.CheckInterval))
		if err != nil || d < time.Minute {
			return nil, fmt.Errorf("check_interval must be a duration of at least 1m, like 6h (got %q)", c.CheckInterval)
		}
		c.CheckEvery = d
	}
	return c, nil
}

// PendingDir holds downloads whose install needed root that wasn't available.
func PendingDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "updateapps", "pending")
}

// LogDir is where build logs go, beside the state file.
func (c *Config) LogDir() string { return filepath.Join(filepath.Dir(c.State), "logs") }

// Vars are the values definitions can reference.
func (c *Config) Vars() def.Vars {
	home, _ := os.UserHomeDir()
	return def.Vars{AppDir: c.AppDir, AppImageDir: c.AppImageDir, Home: home}
}

func expandHome(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// stateDir stands in for the os.UserStateDir Go doesn't have.
func stateDir(home string) string {
	if v := os.Getenv("XDG_STATE_HOME"); v != "" {
		return v
	}
	switch runtime.GOOS {
	case "windows", "darwin", "ios":
		if dir, err := os.UserConfigDir(); err == nil {
			return dir
		}
	}
	return filepath.Join(home, ".local", "state")
}
