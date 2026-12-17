package desktop

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gnoling/updateapps/internal/def"
)

// Menu is a folder in the applications menu for one definition category:.
type Menu struct {
	Name    string `yaml:"name"`
	Comment string `yaml:"comment"`
	Icon    string `yaml:"icon"` // theme icon name, or a file
	// After places it behind another folder, by the <Menuname> the user's
	// menu file has for it. Default: last.
	After string `yaml:"after"`
}

const menuPrefix = "updateapps-"

// MenuCategory is the Categories value that puts a launcher in the folder
// for a definition category.
func MenuCategory(key string) string { return "X-Updateapps-" + key + ";" }

// WriteMenus creates the configured menu folders and returns what it changed.
// The folders are files of our own, merged into the menu. A menu file with a
// fixed <Layout> hides folders it doesn't list, so one line per folder is
// added to the user's, after a backup.
func (d Dirs) WriteMenus() ([]string, error) {
	var did []string
	put := func(path, data string) error {
		if old, err := os.ReadFile(path); err == nil && string(old) == data {
			return nil
		}
		did = append(did, "wrote "+path)
		if d.DryRun {
			return nil
		}
		return writeFile(path, []byte(data))
	}
	merged := filepath.Join(d.MenuConfig, "applications-merged", "updateapps.menu")
	if len(d.Menus) == 0 {
		if _, err := os.Stat(merged); errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
	}

	keys := make([]string, 0, len(d.Menus))
	for k := range d.Menus {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	b.WriteString(`<!DOCTYPE Menu PUBLIC "-//freedesktop//DTD Menu 1.0//EN" "http://www.freedesktop.org/standards/menu-spec/menu-1.0.dtd">
<!-- Written by updateapps from desktop_menus in its config. -->
<Menu>
	<Name>Applications</Name>
`)
	for _, k := range keys {
		m := d.Menus[k]
		e := New(filepath.Join(d.Directories, menuPrefix+k+".directory"))
		e.Set("Type", "Directory")
		e.Set("Name", oneLine(m.Name))
		if m.Comment != "" {
			e.Set("Comment", oneLine(m.Comment))
		}
		if m.Icon != "" {
			e.Set("Icon", oneLine(m.Icon))
		}
		if err := put(e.Path, e.text()); err != nil {
			return did, err
		}
		fmt.Fprintf(&b, "\t<Menu>\n\t\t<Name>%[1]s</Name>\n\t\t<Directory>%[1]s.directory</Directory>\n\t\t<Include><Category>%[2]s</Category></Include>\n\t</Menu>\n",
			menuPrefix+k, strings.TrimSuffix(MenuCategory(k), ";"))
	}
	b.WriteString("</Menu>\n")
	if err := put(merged, b.String()); err != nil {
		return did, err
	}

	file := filepath.Join(d.MenuConfig, os.Getenv("XDG_MENU_PREFIX")+"applications.menu")
	old, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return did, nil // the system's menu: it merges and lists new folders itself
	}
	if err != nil {
		return did, err
	}
	data := old
	for _, k := range keys {
		if data, err = listMenu(data, menuPrefix+k, d.Menus[k].After); err != nil {
			return did, fmt.Errorf("%s: %w", file, err)
		}
	}
	if bytes.Equal(old, data) {
		return did, nil
	}
	did = append(did, "listed the new folders in "+file+" (backup: "+filepath.Base(file)+".updateapps-bak)")
	if d.DryRun {
		return did, nil
	}
	if err := writeFile(file+".updateapps-bak", old); err != nil {
		return did, err
	}
	return did, writeFile(file, data)
}

// listMenu adds <Menuname>name</Menuname> to the root menu's <Layout>, unless
// there's no fixed layout or it already shows the folder. The rest of the
// file keeps its bytes.
func listMenu(data []byte, name, after string) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var path []string
	var text strings.Builder
	last, behind := -1, -1 // ends of the last Menuname, and of after's
	shown := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			text.Reset()
			switch strings.Join(path, "/") {
			case "Menu/Layout": // the last one counts
				last, behind, shown = -1, -1, false
			case "Menu/Layout/Merge":
				for _, a := range t.Attr {
					shown = shown || (a.Name.Local == "type" && (a.Value == "menus" || a.Value == "all"))
				}
			}
		case xml.CharData:
			text.Write(t)
		case xml.EndElement:
			if strings.Join(path, "/") == "Menu/Layout/Menuname" {
				last = int(dec.InputOffset())
				switch strings.TrimSpace(text.String()) {
				case name:
					shown = true
				case after:
					behind = last
				}
			}
			path = path[:len(path)-1]
		}
	}
	if behind >= 0 {
		last = behind
	}
	if shown || last < 0 {
		return data, nil
	}
	// Indent like the line it follows.
	line := data[bytes.LastIndexByte(data[:last], '\n')+1 : last]
	indent := line[:len(line)-len(bytes.TrimLeft(line, " \t"))]
	var out bytes.Buffer
	out.Write(data[:last])
	fmt.Fprintf(&out, "\n%s<Menuname>%s</Menuname>", indent, name)
	out.Write(data[last:])
	return out.Bytes(), nil
}

// configured is the Categories the user's config gives the app, "" for none.
func (d Dirs) configured(app *def.App) string {
	c := d.Categories[app.ID]
	if _, ok := d.Menus[app.Category]; ok && c == "" {
		c = MenuCategory(app.Category)
	}
	return first(c, d.Categories[app.Category])
}

// Moved is a launcher whose Categories changed.
type Moved struct{ Path, From, To string }

// Move gives the app's launchers, the user's own included, the Categories
// the config asks for. No other line changes, and an app the config says
// nothing about is left alone.
func (d Dirs) Move(app *def.App) ([]Moved, error) {
	want := d.configured(app)
	if want == "" {
		return nil, nil
	}
	want = categoryList(want)
	var moved []Moved
	for _, e := range d.launchers(app) {
		from, _ := e.Get("Categories")
		if from != "" && categoryList(from) == want {
			continue
		}
		if !d.DryRun {
			e.Set("Categories", want)
			if err := e.Save(); err != nil {
				return moved, err
			}
		}
		moved = append(moved, Moved{e.Path, from, want})
	}
	return moved, nil
}

func categoryList(c string) string { return strings.TrimSuffix(oneLine(c), ";") + ";" }
