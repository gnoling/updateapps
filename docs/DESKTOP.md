# Desktop integration

Off by default. With `desktop_integration: true` in the config (or "Add installed apps to
the applications menu" in the GUI's settings), every install also writes a launcher, so
the app shows up in your applications menu:

```
~/.local/share/applications/updateapps-<id>.desktop
~/.local/share/updateapps/icons/<id>.png        # or .svg
```

`updateapps desktop [FILTER...]` writes them for what's already installed, without
updating anything, and works whether or not the setting is on. `--dry-run` shows what it
would do. `updateapps desktop --remove [FILTER...]` deletes them again; with no filter,
every launcher updateapps wrote.

## Your own launchers win

- An app gets no launcher if any of your `.desktop` files starts its program, or starts
  anything else in the app's folder (a wrapper script, a second binary).
- Only files marked `X-Updateapps-Managed=true` are ever replaced or removed. To keep an
  edited copy, delete that line from it: it's yours from then on. Add `NoDisplay=true` as
  well and the app stays out of the menu.
- The one command that edits yours is `updateapps desktop --move`, [below](#moving-the-launchers-you-have).
- A launcher is rewritten on every install of its app, so edits to a managed one don't last.

## What goes in it

| Key | From |
|---|---|
| `Name`, `Comment` | the definition's `name:` and `description:` |
| `GenericName`, `Keywords` | `desktop.generic_name` and `desktop.keywords`, when given |
| `Exec` | the installed file; for `extract`, `desktop.exec` or the first of `install.executables`; for `build`, `desktop.exec` or the first artifact |
| `Path` | the program's folder (`extract` only) |
| `Icon` | `desktop.icon`, else the repository's `icons/<id>.svg` or `.png`, else the AppImage's own, else a top-level `<id>`, `<program>`, `icon` or `logo` `.svg`/`.png` in the app's folder |
| `Categories` | your config (`desktop_categories` by id, `desktop_menus`, then `desktop_categories` by `category:`), else `desktop.categories`, else the AppImage's, else from `category:` (emulators: `Game;Emulator;`, ports and games: `Game;`, anything else: `Utility;`) |
| `Terminal`, `StartupWMClass` | `desktop.terminal` / `desktop.wm_class`, else the AppImage's |

AppImages carry a launcher and icon inside them, and that's what is read. It's read
directly, nothing is run. AppImages packed with DwarFS instead of squashfs can't be read
this way: they get a launcher without an icon unless the definition names one.

`deb` and `flatpak` installs bring their own launchers, and `install: none` has nothing
to start.

## In a definition

All optional:

```yaml
desktop:
  exec: bin/aegisub                  # extract and build only: the program, relative to install.dest
  args: '%f'                         # flags or a field code, after the program
  icon: share/icons/aegisub.svg      # relative to install.dest, or an https URL
  categories: AudioVideo;Video;
  terminal: false
  wm_class: aegisub
  generic_name: Subtitle Editor      # what kind of thing it is
  keywords: [subtitles, ass, srt]    # extra words the menu's search matches
```

A repository can ship icons: `icons/<id>.png` or `.svg` in the folder its definitions
are in. One there is used unless the definition names another.

```yaml
desktop: false                       # a command-line tool or daemon: no launcher
```

`exec` and a local `icon` can't point outside `install.dest`.

## Your menu's categories

Definitions use freedesktop's categories. If your menu is organised differently, map a
definition's `category:`, or a single app's id, to the `Categories` you want in the
config. It wins over the definition and the AppImage, and an id wins over a category:

```yaml
desktop_categories:
  emulators: X-XFCE;menulibre-emulation;
  dosbox-staging: X-XFCE;menulibre-emulation;
```

## Folders of your own

`desktop_menus` adds folders to the menu, each for the definitions of one `category:`:

```yaml
desktop_menus:
  ports:
    name: Ports & Recomps
    comment: Native ports and recompilations    # optional
    icon: applications-games                    # optional: a theme icon or a file
    after: menulibre-emulation                  # optional: the folder to follow; default last
```

Launchers in that category get `Categories=X-Updateapps-ports;`. Use the same value in
`desktop_categories` to put one more app there.

The folders are written with the launchers, or by `--move`:

```
~/.local/share/desktop-directories/updateapps-ports.directory
~/.config/menus/applications-merged/updateapps.menu
```

A menu arranged with an editor such as MenuLibre has a fixed order in
`~/.config/menus/<prefix>applications.menu`, and folders it doesn't list stay hidden. A
`<Menuname>` line is added there for each new folder, and the file as it was is kept as
`.updateapps-bak`. `after:` is a `<Menuname>` from that file. Tested with XFCE.

## Moving the launchers you have

`updateapps desktop --move [FILTER...]` applies `desktop_menus` and `desktop_categories`
to existing launchers, **including your own**. It changes their `Categories` line and
nothing else, and prints the old value. Apps your config says nothing about are left alone.
A filter can also be a category. Look first:

```
updateapps desktop --move --dry-run ports
```
