# updateapps in Linux Mint's Update Manager

`mintupdate-7.1.4.1.patch` adds updateapps as a third update source to mintupdate,
beside apt and Flatpak. mintupdate has no plugin interface, so this is a patch to its
source package.

What it does:

- **Refresh** runs `updateapps repos pull`.
- **Every list refresh** runs `updateapps check --json`, alongside apt's and Flatpak's
  refresh rather than after them. Each enabled app with a new
  version becomes a row, with its description and homepage in the details pane. Apps with
  `install: flatpak` are left to mintupdate's own Flatpak source.
- **Install Updates** runs `updateapps update --exact --json <ids>` for the ticked rows,
  as the user, after apt and Flatpak. A progress dialog shows what's downloading,
  building or installing; Cancel stops updateapps, which records nothing it didn't
  finish. Failures and install notices are shown in a dialog afterwards.
- **History of Updates** lists them, from `~/.linuxmint/mintupdate/updateapps-updates.log`.
- **The ignore menu** works on the app id: "current update" ignores `id=version`, "all
  future" ignores `id`.

The source is on when `updateapps` is on `PATH` or in `~/.local/bin`. Automatic upgrades
(`mintupdate-cli`, as root) don't include it.

## Build

```sh
apt-get source mintupdate
cd mintupdate-7.1.4.1
patch -p1 --no-backup-if-mismatch < .../contrib/mintupdate/mintupdate-7.1.4.1.patch
dch --local +updateapps "Add updateapps as an update source."
debuild -us -uc
sudo apt install ../mintupdate_*+updateapps1_all.deb
```

### What was built

| | |
|---|---|
| Base | `mintupdate` 7.1.4.1 (`apt-get source mintupdate`) |
| Local version | `7.1.4.1+updateapps1`, built 2026-12-15 |
| Build needs | `devscripts`, plus `debhelper`, `python3`, `dh-python` (`sudo apt build-dep mintupdate`) |

The patch in this folder, applied to the pristine 7.1.4.1 source, gives the tree that
`+updateapps1` was built from; only `debian/changelog` differs. Built from 7.1.4 before:

- `7.1.4+updateapps1`: add updateapps as an update source.
- `7.1.4+updateapps2`: progress dialog with Cancel while updating; tell rolling builds apart.
- `7.1.4+updateapps3`: check in the background while apt and Flatpak refresh.

7.1.4.1 took the `+updateapps3` patch unchanged (line offsets only). Name the version with
`dch -v <upstream>+updateapps<n>`: Mint's plain version sorts above `7.1.4+updateappsN`.
`--no-backup-if-mismatch` keeps `patch` from leaving `.orig` files in the tree on offsets.

A Mint release of mintupdate replaces the package. Apply the patch again to the new
source, and refresh the patch if it no longer applies.

## Notes

- If the updateapps GUI runs too, set its `check_interval: off`, or each update is
  announced twice.
- A rolling build whose display version doesn't change (`continuous`, `nightly`) shows
  with a short hash of its real version (`continuous-e29a7dd9`), so "ignore the current
  update" ignores only that build.
- For testing, `UPDATEAPPS_CONFIG` passes `--config` to every updateapps call.
