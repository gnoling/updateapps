package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/spf13/cobra"

	"github.com/gnoling/updateapps/internal/config"
	"github.com/gnoling/updateapps/internal/def"
	"github.com/gnoling/updateapps/internal/desktop"
	"github.com/gnoling/updateapps/internal/fetch"
)

// LauncherDirs is where launchers go, with icon URLs fetched through client.
func LauncherDirs(cfg *config.Config, client *fetch.Client) (desktop.Dirs, error) {
	dirs, err := desktop.DefaultDirs()
	if err != nil {
		return dirs, err
	}
	dirs.Categories = cfg.DesktopCategories
	dirs.Menus = cfg.DesktopMenus
	dirs.Download = func(ctx context.Context, url, file string) error {
		return client.Download(ctx, url, file, fetch.DownloadOpts{})
	}
	return dirs, nil
}

// Launcher is the engine's after-install step, or nil when the config
// doesn't ask for desktop integration.
func Launcher(cfg *config.Config, client *fetch.Client) func(context.Context, *def.App) (string, error) {
	if !cfg.DesktopIntegration {
		return nil
	}
	var menus sync.Once // jobs run this in parallel
	return func(ctx context.Context, app *def.App) (string, error) {
		dirs, err := LauncherDirs(cfg, client)
		if err != nil {
			return "", err
		}
		res, err := dirs.Write(ctx, app)
		if err != nil {
			return "", err
		}
		line := res.String()
		if res.Outcome == desktop.Written && res.Note != "" {
			line += " (" + res.Note + ")"
		}
		if res.Outcome == desktop.Written {
			menus.Do(func() {
				if _, err := dirs.WriteMenus(); err != nil {
					line += " (menu folders: " + err.Error() + ")"
				}
			})
		}
		return line, nil
	}
}

func desktopCommand(f *flags) *cobra.Command {
	var remove, move bool
	cmd := &cobra.Command{
		Use:   "desktop [FILTER...]",
		Short: "Write menu launchers for installed apps, or remove them",
		Long: `Write a launcher and icon into the applications menu for each matching app
that's installed, without updating anything. With desktop_integration: true
in the config, updates do this as they install.

An app you already have a launcher for is left to you, and only launchers
marked X-Updateapps-Managed=true are ever replaced or removed.

--move creates the menu folders in desktop_menus and puts existing launchers
where desktop_menus and desktop_categories say, your own included: it changes
their Categories line and nothing else. It covers disabled apps too, and a
filter can also be a category, such as ports.

--remove deletes the launchers written for matching apps; with no filter,
every launcher this program wrote.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if move {
				return desktopMove(f, args)
			}
			return desktopRun(cmd.Context(), f, args, remove)
		},
	}
	cmd.Flags().BoolVar(&remove, "remove", false, "remove the launchers instead")
	cmd.Flags().BoolVar(&move, "move", false, "set the Categories of existing launchers, yours included, from the config")
	cmd.MarkFlagsMutuallyExclusive("move", "remove")
	return cmd
}

// writeMenus creates the configured menu folders and says what changed.
func writeMenus(dirs desktop.Dirs, would string) error {
	did, err := dirs.WriteMenus()
	for _, line := range did {
		fmt.Printf("%smenu: %s\n", would, line)
	}
	if err != nil {
		return fmt.Errorf("menu folders: %w", err)
	}
	return nil
}

func desktopMove(f *flags, filters []string) error {
	cfg, apps, defErrs, err := load(f)
	if err != nil {
		return err
	}
	reportDefErrors(defErrs)
	if len(cfg.DesktopMenus) == 0 && len(cfg.DesktopCategories) == 0 {
		return &exitError{ExitConfig, "nothing to go by: the config has no desktop_menus or desktop_categories"}
	}
	dirs, err := LauncherDirs(cfg, nil)
	if err != nil {
		return err
	}
	dirs.DryRun = f.dryRun
	would := ""
	if f.dryRun {
		would = "dry run: "
	}
	selected := apps
	if len(filters) > 0 {
		byName := map[string]bool{}
		for _, a := range def.Select(apps, filters) {
			byName[a.ID] = true
		}
		selected = nil
		for _, a := range apps {
			if byName[a.ID] || slices.Contains(filters, a.Category) {
				selected = append(selected, a)
			}
		}
		if len(selected) == 0 {
			return &exitError{ExitConfig, "no apps match " + filters[0]}
		}
	}
	if err := writeMenus(dirs, would); err != nil {
		return err
	}
	seen := map[string]bool{} // two definitions can share a folder
	for _, a := range selected {
		moved, err := dirs.Move(a)
		for _, m := range moved {
			if !seen[m.Path] {
				seen[m.Path] = true
				fmt.Printf("%s%s: %s: %s -> %s\n", would, a.ID, filepath.Base(m.Path), m.From, m.To)
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", a.ID, err)
		}
	}
	fmt.Printf("%sMoved %d launchers in %s\n", would, len(seen), dirs.Applications)
	return nil
}

func desktopRun(ctx context.Context, f *flags, filters []string, remove bool) error {
	cfg, apps, defErrs, err := load(f)
	if err != nil {
		return err
	}
	reportDefErrors(defErrs)
	dirs, err := LauncherDirs(cfg, fetch.New(fetch.GitHubToken(cfg.GitHubToken)))
	if err != nil {
		return err
	}
	dirs.DryRun = f.dryRun
	selected := def.Select(apps, filters)
	if len(selected) == 0 && len(filters) > 0 {
		return &exitError{ExitConfig, "no apps match " + filters[0]}
	}
	would := ""
	if f.dryRun {
		would = "dry run: "
	}

	if remove {
		ids := dirs.Managed()
		if len(filters) > 0 {
			ids = nil
			for _, a := range selected {
				ids = append(ids, a.ID)
			}
		}
		n := 0
		for _, id := range ids {
			ok, err := dirs.Remove(id)
			if err != nil {
				return err
			}
			if ok {
				n++
				fmt.Printf("%s%s: removed %s\n", would, id, dirs.Path(id))
			}
		}
		fmt.Printf("%sRemoved %d launchers from %s\n", would, n, dirs.Applications)
		return nil
	}

	if err := writeMenus(dirs, would); err != nil {
		return err
	}
	var written, kept, failed int
	for _, a := range selected {
		res, err := dirs.Write(ctx, a)
		switch {
		case err != nil:
			failed++
			fmt.Fprintf(os.Stderr, "%s: %v\n", a.ID, err)
		case res.Outcome == desktop.Written:
			written++
			fmt.Printf("%s%s: %s\n", would, a.ID, res)
			if res.Note != "" {
				fmt.Printf("  %s\n", res.Note)
			}
		case res.Outcome == desktop.Kept:
			kept++
			if cfg.Verbose > 0 {
				fmt.Printf("%s: %s\n", a.ID, res)
			}
		case cfg.Verbose > 0 || len(filters) > 0:
			fmt.Printf("%s: %s\n", a.ID, res)
		}
	}
	fmt.Printf("%sWrote %d launchers to %s; %d apps have one of yours\n", would, written, dirs.Applications, kept)
	if failed > 0 {
		return &exitError{code: ExitAppFailed}
	}
	return nil
}
