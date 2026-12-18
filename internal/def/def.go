// Package def holds the YAML app-definition types, loading and validation.
package def

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Source types.
const (
	SourceGitHubRelease = "github-release"
	SourceGitHubActions = "github-actions"
	SourceForgejo       = "forgejo"
	SourceGitLab        = "gitlab"
	SourceHTML          = "html"
	SourceHTTPETag      = "http-etag"
	SourceJSON          = "json"
	SourceYAML          = "yaml"
	SourceScript        = "script"
	SourceFlatpak       = "flatpak"
	SourceGit           = "git" // a branch head; pairs with install: build
)

// Install types.
const (
	InstallFile       = "file"
	InstallExtract    = "extract"
	InstallExtractOne = "extract-one"
	InstallNone       = "none"
	InstallDeb        = "deb"     // system package via apt; batched, needs root
	InstallFlatpak    = "flatpak" // bundle, flatpakref, or an app from a configured remote
	InstallBuild      = "build"   // compile a git checkout; shell steps, so it needs trust
)

// DefaultBuildTimeout bounds a build (checkout and steps) when install.timeout
// doesn't.
const DefaultBuildTimeout = 2 * time.Hour

// System reports whether the install goes through a package manager: no dest,
// installed in the end-of-run batch.
func (in Install) System() bool { return in.Type == InstallDeb || in.Type == InstallFlatpak }

// Default asset patterns match bash gh_get and fj_get.
const (
	DefaultAssetGlob         = "*AppImage"
	DefaultForgejoAssetRegex = `\.AppImage$`
)

// App is one definition file. ID and Path come from the file, not its contents.
type App struct {
	ID   string `yaml:"-"`
	Path string `yaml:"-"`
	// Repo is the repository it came from. Blocked, if set, is why it may not
	// run (untrusted repository).
	Repo    string `yaml:"-"`
	Blocked string `yaml:"-"`

	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Category    string `yaml:"category"`
	// Homepage overrides the page derived from the source (see HomepageURL).
	Homepage string   `yaml:"homepage"`
	Enabled  *bool    `yaml:"enabled"`
	Notes    string   `yaml:"notes"`
	Insecure bool     `yaml:"insecure"`
	Source   Source   `yaml:"source"`
	Asset    *Asset   `yaml:"asset"`
	Install  Install  `yaml:"install"`
	Post     []string `yaml:"post"`
	Notice   string   `yaml:"notice"`
	// Setup is what a new install needs from the user before it works: game
	// data, a BIOS, a first-run step. Shown after the first install only.
	Setup string `yaml:"setup"`
	// Desktop shapes the menu launcher, where the user has asked for them.
	Desktop Desktop `yaml:"desktop"`
}

// Desktop describes the app's menu launcher: a mapping, or false for an app
// that shouldn't have one (a command-line tool). Everything has a default.
type Desktop struct {
	Off bool `yaml:"-"` // desktop: false

	// Exec is the program to start, relative to install.dest (extract and
	// build only). Default: the first of install.executables or artifacts.
	Exec string `yaml:"exec"`
	// Args follow the program: flags, or a field code such as %f.
	Args string `yaml:"args"`
	// Icon is a file relative to install.dest, or an https URL. Default:
	// icons/<id>.png or .svg beside the definition, else the AppImage's own.
	Icon       string `yaml:"icon"`
	Categories string `yaml:"categories"`
	Terminal   *bool  `yaml:"terminal"`
	WMClass    string `yaml:"wm_class"`
	// GenericName says what kind of thing it is ("Nintendo 64 Emulator").
	GenericName string `yaml:"generic_name"`
	// Keywords are extra words the menu's search matches.
	Keywords []string `yaml:"keywords"`
}

// Empty reports a definition with no desktop: block.
func (d Desktop) Empty() bool {
	return !d.Off && d.Exec == "" && d.Args == "" && d.Icon == "" && d.Categories == "" &&
		d.Terminal == nil && d.WMClass == "" && d.GenericName == "" && len(d.Keywords) == 0
}

func (d *Desktop) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var on bool
		if err := n.Decode(&on); err != nil || on {
			return fmt.Errorf("line %d: desktop must be false or a mapping", n.Line)
		}
		d.Off = true
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: desktop must be false or a mapping", n.Line)
	}
	// Node.Decode ignores KnownFields.
	for i := 0; i < len(n.Content); i += 2 {
		switch k := n.Content[i]; k.Value {
		case "exec", "args", "icon", "categories", "terminal", "wm_class", "generic_name", "keywords":
		default:
			return fmt.Errorf("line %d: field %s not found in desktop", k.Line, k.Value)
		}
	}
	type plain Desktop
	return n.Decode((*plain)(d))
}

// Program is what the launcher starts, or "" when the definition doesn't say
// enough to know (or the install has no file of its own).
func (a *App) Program() string {
	in := a.Install
	switch in.Type {
	case InstallFile, InstallExtractOne:
		return in.Dest
	case InstallExtract:
		rel := a.Desktop.Exec
		if rel == "" && len(in.Executables) > 0 && !strings.ContainsAny(in.Executables[0], "*?[") {
			rel = in.Executables[0]
		}
		if rel != "" {
			return filepath.Join(in.Dest, filepath.FromSlash(rel))
		}
	case InstallBuild:
		rel := filepath.FromSlash(a.Desktop.Exec)
		if rel == "" && len(in.Artifacts) > 0 {
			rel = in.Artifacts[0].Installed()
		}
		if rel != "" {
			return filepath.Join(in.Dest, rel)
		}
	}
	return ""
}

// ScriptPath resolves source.script_file, which is relative to the definition.
func (a *App) ScriptPath() string {
	if filepath.IsAbs(a.Source.ScriptFile) {
		return a.Source.ScriptFile
	}
	return filepath.Join(filepath.Dir(a.Path), a.Source.ScriptFile)
}

// HomepageURL is the project's page: homepage:, else the repository on its
// git host or the app's page on Flathub. "" when neither says.
func (a *App) HomepageURL() string {
	s := a.Source
	host := strings.TrimSuffix(s.Host, "/")
	if host != "" && !strings.Contains(host, "://") {
		host = "https://" + host
	}
	switch {
	case a.Homepage != "":
		return a.Homepage
	case s.Type == SourceGitHubRelease || s.Type == SourceGitHubActions:
		return "https://github.com/" + s.Repo
	case s.Type == SourceForgejo:
		return host + "/" + s.Repo
	case s.Type == SourceGitLab && host == "":
		return "https://gitlab.com/" + s.Project
	case s.Type == SourceGitLab:
		return host + "/" + s.Project
	case s.Type == SourceFlatpak && s.App != "" && s.Remote == "flathub":
		return "https://flathub.org/apps/" + s.App
	case s.Type == SourceGit:
		return strings.TrimSuffix(strings.TrimSuffix(s.URL, "/"), ".git")
	}
	return ""
}

// IsEnabled reports whether the app runs without being named explicitly.
func (a *App) IsEnabled() bool { return a.Enabled == nil || *a.Enabled }

// Source is the union of every source type's fields; validation rejects those
// that don't apply.
type Source struct {
	Type string `yaml:"type"`

	// github-release, github-actions, forgejo
	Repo        string `yaml:"repo"`
	Channel     string `yaml:"channel"`
	Tag         string `yaml:"tag"`
	VersionFrom string `yaml:"version_from"`
	// SkipUnmatched takes the newest release that has a matching asset instead
	// of failing on the latest.
	SkipUnmatched bool `yaml:"skip_unmatched"`

	// github-actions
	Workflow      string `yaml:"workflow"`
	Branch        string `yaml:"branch"`
	Event         string `yaml:"event"`
	Status        string `yaml:"status"`
	Artifact      string `yaml:"artifact"`
	ArtifactRegex string `yaml:"artifact_regex"`

	// forgejo
	Host string `yaml:"host"`

	// gitlab
	Project string `yaml:"project"`

	// html, http-etag, json, yaml; git (the repository to clone)
	URL          string `yaml:"url"`
	Command      string `yaml:"command"`
	Select       string `yaml:"select"`
	Attr         string `yaml:"attr"`
	IncludeRegex string `yaml:"include_regex"`
	ExcludeRegex string `yaml:"exclude_regex"`
	Pick         string `yaml:"pick"`
	Version      string `yaml:"version"`
	Download     string `yaml:"download"`
	URLJQ        string `yaml:"url_jq"`

	// Extra request headers (html, http-etag, json, yaml).
	Headers map[string]string `yaml:"headers"`

	// flatpak: a .flatpakref URL, or an app on a remote that's already configured
	Ref    string `yaml:"ref"`
	Remote string `yaml:"remote"`
	App    string `yaml:"app"`

	// script
	Lua        string `yaml:"lua"`
	ScriptFile string `yaml:"script_file"`

	// git: branch (default: the remote's HEAD), or tag (a glob; the newest
	// match, less exclude_regex), and whether to check out submodules too.
	Submodules bool `yaml:"submodules"`
}

// Asset selects a release asset: a glob string or a mapping.
type Asset struct {
	Glob         string `yaml:"glob"`
	Regex        string `yaml:"regex"`
	ExcludeRegex string `yaml:"exclude_regex"`
	Pick         string `yaml:"pick"`
}

func (a *Asset) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		a.Glob = n.Value
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: asset must be a glob string or a mapping", n.Line)
	}
	// Decode via an alias to avoid recursion; check keys by hand because
	// Node.Decode ignores KnownFields.
	for i := 0; i < len(n.Content); i += 2 {
		switch k := n.Content[i]; k.Value {
		case "glob", "regex", "exclude_regex", "pick":
		default:
			return fmt.Errorf("line %d: field %s not found in asset", k.Line, k.Value)
		}
	}
	type plain Asset
	return n.Decode((*plain)(a))
}

type Install struct {
	Type        string   `yaml:"type"`
	Dest        string   `yaml:"dest"`
	Strip       int      `yaml:"strip"`
	Nested      bool     `yaml:"nested"`
	Exclude     []string `yaml:"exclude"`
	Executables []string `yaml:"executables"`
	Member      string   `yaml:"member"`
	MemberCI    bool     `yaml:"member_ci"`

	// The deb package name or flatpak application id. Optional; lets
	// mark-current ask the package manager without downloading.
	Package string `yaml:"package"`
	// flatpak: user or system; empty means the configured default.
	Scope string `yaml:"scope"`

	// build: shell steps run in the work tree, then artifacts (paths or globs
	// in it) are copied into dest by base name. Timeout bounds the whole
	// build; default DefaultBuildTimeout.
	Steps     []string   `yaml:"steps"`
	Artifacts []Artifact `yaml:"artifacts"`
	Timeout   string     `yaml:"timeout"`
	// Clean overrides the config's clean_builds for this app: true wipes
	// untracked files (build directories) before every build, false keeps
	// them. A reinstall cleans either way.
	Clean *bool `yaml:"clean"`
	// Needs lists what the steps assume is installed; checked before anything
	// is cloned, so a missing -dev package is a clear message, not a compiler
	// error ten minutes in.
	Needs Needs `yaml:"needs"`
}

// Needs are a build's prerequisites: programs on PATH, pkg-config modules
// (distro-neutral, and they prove the headers are there), and the Debian
// package names, which are checked where dpkg exists and quoted in the hint
// otherwise.
type Needs struct {
	Commands  []string `yaml:"commands"`
	PkgConfig []string `yaml:"pkg-config"`
	Apt       []string `yaml:"apt"`
}

func (n Needs) Empty() bool { return len(n.Commands)+len(n.PkgConfig)+len(n.Apt) == 0 }

// Artifact is a build output: a path or glob in the work tree, written as a
// string, or {from, to} to install it under another name.
type Artifact struct {
	From string `yaml:"from"`
	To   string `yaml:"to"` // relative to dest; default: From's base name
}

func (a *Artifact) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		a.From = n.Value
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: an artifact is a path or {from, to}", n.Line)
	}
	for i := 0; i < len(n.Content); i += 2 {
		switch k := n.Content[i]; k.Value {
		case "from", "to":
		default:
			return fmt.Errorf("line %d: field %s not found in artifact", k.Line, k.Value)
		}
	}
	type plain Artifact
	return n.Decode((*plain)(a))
}

// Installed is where the artifact lands, relative to dest, or "" when a glob
// decides at build time.
func (a Artifact) Installed() string {
	if a.To != "" {
		return filepath.FromSlash(a.To)
	}
	if strings.ContainsAny(a.From, "*?[") {
		return ""
	}
	return filepath.Base(filepath.FromSlash(a.From))
}

// BuildTimeout is install.timeout parsed; validation has checked it.
func (in Install) BuildTimeout() time.Duration {
	if d, err := time.ParseDuration(in.Timeout); err == nil && d > 0 {
		return d
	}
	return DefaultBuildTimeout
}
