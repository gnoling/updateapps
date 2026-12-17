package desktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixedMenu = `<?xml version="1.0" encoding="UTF-8" ?>
<!DOCTYPE Menu PUBLIC '-//freedesktop//DTD Menu 1.0//EN' 'http://standards.freedesktop.org/menu-spec/menu-1.0.dtd'>
<Menu>
	<Name>Xfce</Name>
	<Menu>
		<Name>Games</Name>
		<Layout><Merge type="menus" /><Menuname>emu</Menuname></Layout>
	</Menu>
	<Layout>
		<Menuname>Games</Menuname>
		<Menuname>emu</Menuname>
		<Separator />
		<Menuname>Other</Menuname>
		<Filename>x.desktop</Filename>
	</Layout>
</Menu>
`

func TestListMenu(t *testing.T) {
	line := "\n\t\t<Menuname>new</Menuname>"
	for name, c := range map[string]struct{ in, after, want string }{
		"after":         {fixedMenu, "emu", strings.Replace(fixedMenu, "\t\t<Menuname>emu</Menuname>\n", "\t\t<Menuname>emu</Menuname>"+line+"\n", 1)},
		"last":          {fixedMenu, "", strings.Replace(fixedMenu, "<Menuname>Other</Menuname>", "<Menuname>Other</Menuname>"+line, 1)},
		"unknown after": {fixedMenu, "nope", strings.Replace(fixedMenu, "<Menuname>Other</Menuname>", "<Menuname>Other</Menuname>"+line, 1)},
		"merges menus":  {strings.Replace(fixedMenu, "<Separator />", `<Merge type="menus"/>`, 1), "", strings.Replace(fixedMenu, "<Separator />", `<Merge type="menus"/>`, 1)},
		"no layout":     {"<Menu><Name>Xfce</Name></Menu>", "", "<Menu><Name>Xfce</Name></Menu>"},
	} {
		got, err := listMenu([]byte(c.in), "new", c.after)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %v\n%s", name, err, got)
		}
		again, err := listMenu(got, "new", c.after)
		if err != nil || string(again) != string(got) {
			t.Errorf("%s: not idempotent: %v\n%s", name, err, again)
		}
	}
	if _, err := listMenu([]byte("<Menu><Layout>"), "new", ""); err == nil {
		t.Error("a broken menu file was accepted")
	}
}

func TestWriteMenus(t *testing.T) {
	t.Setenv("XDG_MENU_PREFIX", "xfce-")
	d, app := dirs(t), extracted(t)
	root := filepath.Dir(d.Applications)
	d.Directories, d.MenuConfig = filepath.Join(root, "directories"), filepath.Join(root, "menus")
	if did, err := d.WriteMenus(); err != nil || did != nil {
		t.Fatalf("nothing configured: %v, %v", did, err)
	}
	file := filepath.Join(d.MenuConfig, "xfce-applications.menu")
	put(t, file, fixedMenu, 0o600)
	d.Menus = map[string]Menu{"emulators": {Name: "Emus & such", After: "emu"}}

	d.DryRun = true
	if did, err := d.WriteMenus(); err != nil || len(did) != 3 {
		t.Fatalf("dry run: %v, %v", did, err)
	}
	if _, err := os.Stat(d.Directories); !os.IsNotExist(err) || read(t, file) != fixedMenu {
		t.Error("the dry run wrote something")
	}
	d.DryRun = false
	if did, err := d.WriteMenus(); err != nil || len(did) != 3 {
		t.Fatalf("%v, %v", did, err)
	}
	if got := read(t, filepath.Join(d.Directories, "updateapps-emulators.directory")); got != "[Desktop Entry]\nType=Directory\nName=Emus & such\n" {
		t.Errorf("directory:\n%s", got)
	}
	if got := read(t, filepath.Join(d.MenuConfig, "applications-merged", "updateapps.menu")); !strings.Contains(got, "<Category>X-Updateapps-emulators</Category>") {
		t.Errorf("merged:\n%s", got)
	}
	if !strings.Contains(read(t, file), "<Menuname>updateapps-emulators</Menuname>") || read(t, file+".updateapps-bak") != fixedMenu {
		t.Error("the menu file wasn't edited, or has no backup")
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	if did, err := d.WriteMenus(); err != nil || did != nil {
		t.Errorf("second run: %v, %v", did, err)
	}

	res, err := d.Write(context.Background(), app)
	if err != nil || !strings.Contains(read(t, res.Path), "Categories=X-Updateapps-emulators;\n") {
		t.Errorf("%+v, %v", res, err)
	}
	// Dropping the folder from the config empties the merged file.
	d.Menus = nil
	if _, err := d.WriteMenus(); err != nil || strings.Contains(read(t, filepath.Join(d.MenuConfig, "applications-merged", "updateapps.menu")), "Category") {
		t.Errorf("the folder is still merged: %v", err)
	}
}

func TestMove(t *testing.T) {
	d, app := dirs(t), extracted(t)
	one, two := filepath.Join(d.Applications, "one.desktop"), filepath.Join(d.Applications, "two.desktop")
	body := "# mine\n[Desktop Entry]\nCategories=Game;\nExec=\"" + app.Install.Dest + "/gearboy\"\n\n[Desktop Action x]\nCategories=no\n"
	put(t, one, body, 0o644)
	put(t, two, "[Desktop Entry]\nExec=\""+app.Install.Dest+"/other\"\n", 0o644)
	put(t, filepath.Join(d.Applications, "not.desktop"), "[Desktop Entry]\nExec=/bin/true\nCategories=Game;\n", 0o644)

	if moved, err := d.Move(app); err != nil || moved != nil {
		t.Fatalf("the config says nothing: %v, %v", moved, err)
	}
	d.Menus = map[string]Menu{"emulators": {Name: "E"}}
	d.DryRun = true
	if moved, err := d.Move(app); err != nil || len(moved) != 2 || read(t, one) != body {
		t.Fatalf("dry run: %v, %v", moved, err)
	}
	d.DryRun = false
	if moved, err := d.Move(app); err != nil || len(moved) != 2 || moved[0].From != "Game;" {
		t.Fatalf("%v, %v", moved, err)
	}
	if got := read(t, one); got != strings.Replace(body, "Categories=Game;", "Categories=X-Updateapps-emulators;", 1) {
		t.Errorf("more than Categories changed:\n%s", got)
	}
	if moved, _ := d.Move(app); moved != nil {
		t.Errorf("moved again: %v", moved)
	}
	// The app's id beats its category's folder.
	d.Categories = map[string]string{"gearboy": "Game;X-Mine"}
	if moved, err := d.Move(app); err != nil || len(moved) != 2 || moved[0].To != "Game;X-Mine;" {
		t.Errorf("%v, %v", moved, err)
	}
}
