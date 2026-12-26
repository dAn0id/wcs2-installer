package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
	"time"
)

const home = "addons/wcs2_installer"
const pending = home + "/incomplete"
const complete = home + "/installed"

func inspect(r *os.Root, p string) (bool, error) {
	for cur := p; cur != "."; cur = path.Dir(cur) {
		st, err := r.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			return false, fmt.Errorf("review symbolic link %s", cur)
		}
		if cur == p && !st.Mode().IsRegular() {
			return false, fmt.Errorf("expected a regular file at %s", p)
		}
	}
	_, err := r.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}
func read(r *os.Root, p string) ([]byte, error) {
	exists, err := inspect(r, p)
	if err != nil || !exists {
		return nil, err
	}
	info, err := r.Stat(p)
	if err != nil {
		return nil, err
	}
	if info.Size() > 4<<20 {
		return nil, fmt.Errorf("oversized config %s", p)
	}
	return r.ReadFile(p)
}
func present(r *os.Root, i int) (int, error) {
	n := 0
	for _, marker := range markers[i] {
		matches, err := fs.Glob(r.FS(), marker)
		if err != nil {
			return 0, err
		}
		for _, name := range matches {
			ok, err := inspect(r, name)
			if err != nil {
				return 0, err
			}
			if ok {
				st, err := r.Stat(name)
				if err != nil {
					return 0, err
				}
				if st.Size() == 0 {
					return 0, fmt.Errorf("empty file %s. Restore from backup", name)
				}
				n++
				break
			}
		}
	}
	return n, nil
}

type plan struct {
	root          *os.Root
	stage         string
	files         []string
	config        string
	before, after []byte
}

func (p *plan) validate(stage *os.Root) error {
	err := fs.WalkDir(stage.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || name == cfg {
			return nil
		}
		exists, err := inspect(p.root, name)
		if err != nil {
			return err
		}
		if !exists {
			p.files = append(p.files, name)
			return nil
		}
		if strings.HasSuffix(name, ".dll") || strings.HasSuffix(name, ".so") || strings.HasSuffix(name, ".vdf") || strings.HasSuffix(name, ".deps.json") || strings.HasSuffix(name, ".runtimeconfig.json") {
			a, err := p.root.ReadFile(name)
			if err != nil {
				return err
			}
			b, err := stage.ReadFile(name)
			if err != nil {
				return err
			}
			if !bytes.Equal(a, b) {
				return fmt.Errorf("version conflict in %s. Restore a matching package before repair", name)
			}
		}
		return nil
	})
	// Expose plugin entry points after dependencies.
	sort.SliceStable(p.files, func(i, j int) bool { return priority(p.files[i]) < priority(p.files[j]) })
	return err
}
func priority(s string) int {
	if strings.HasSuffix(s, ".vdf") {
		return 2
	}
	if strings.HasSuffix(s, "/WCS2.dll") {
		return 1
	}
	return 0
}
func exclusive(r *os.Root, name string, data []byte) error {
	f, err := r.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err != nil {
		return err
	}
	return ce
}
func (p *plan) commit(mark bool) (err error) {
	root := p.root
	config := !bytes.Equal(p.before, p.after)
	backup := ""
	var temp string
	if config {
		if err = root.MkdirAll(path.Dir(p.config), 0755); err != nil {
			return err
		}
		if p.before != nil {
			backup = home + "/backup-" + time.Now().UTC().Format("20060102-150405.000000000") + "-" + path.Base(p.config)
			if err = exclusive(root, backup, p.before); err != nil {
				return err
			}
			notice("Backup:", backup)
		}
		temp = p.stage + "/updated"
		if err = exclusive(root, temp, p.after); err != nil {
			return err
		}
	}
	journal := fmt.Sprintf("Staging %s\nConfig %s\nBackup %s\nPlanned new files\n%s\n", p.stage, p.config, backup, strings.Join(p.files, "\n"))
	if err = exclusive(root, pending, []byte(journal)); err != nil {
		return err
	}
	added := []string{}
	changed := false
	defer func() {
		if err == nil {
			return
		}
		failed := false
		if changed {
			current, e := read(root, p.config)
			if e != nil || !bytes.Equal(current, p.after) {
				failed = true
			} else if backup != "" {
				if exclusive(root, p.stage+"/rollback", p.before) != nil || root.Rename(p.stage+"/rollback", p.config) != nil {
					failed = true
				}
			} else if root.Remove(p.config) != nil {
				failed = true
			}
		}
		for i := len(added) - 1; i >= 0; i-- {
			name := added[i]
			a, e := root.Lstat(name)
			b, be := root.Lstat(p.stage + "/" + name)
			if e != nil || be != nil || !os.SameFile(a, b) || root.Remove(name) != nil {
				failed = true
			}
		}
		if failed || root.Remove(pending) != nil {
			notice("STOP. Incomplete rollback. Stop server and review", pending, "with your backup.")
		} else {
			notice("Rolled back file changes.")
		}
	}()
	for _, name := range p.files {
		if err = root.MkdirAll(path.Dir(name), 0755); err != nil {
			return err
		}
		if err = root.Link(p.stage+"/"+name, name); err != nil {
			return err
		}
		added = append(added, name)
	}
	if config {
		now, e := read(root, p.config)
		if e != nil {
			return e
		}
		if (now == nil) != (p.before == nil) || !bytes.Equal(now, p.before) {
			return fmt.Errorf("%s changed during setup. Review and retry", p.config)
		}
		if p.before == nil {
			err = root.Link(temp, p.config)
		} else {
			err = root.Rename(temp, p.config)
		}
		if err != nil {
			return err
		}
		changed = true
	}
	if mark {
		exists, e := inspect(root, complete)
		if e != nil {
			return e
		}
		if !exists {
			if err = exclusive(root, complete, []byte("Installed. Automatic repair disabled.\n")); err != nil {
				return err
			}
		}
	}
	if err = root.Remove(pending); err != nil {
		return err
	}
	return nil
}

type fetcher func(pkg, *os.File) error

func notice(args ...any) {
	fmt.Println(append([]any{"[WCS2 Setup]"}, args...)...)
}

func noticef(format string, args ...any) {
	fmt.Printf("[WCS2 Setup] "+format, args...)
}

// Only the helper sleeps. CS2 can keep processing frames and console commands.
func countdown(emit func(...any)) {
	for remaining := 10; remaining > 0; remaining-- {
		unit := "seconds"
		if remaining == 1 {
			unit = "second"
		}
		emit("WCS2 Installation starts in", remaining, unit+"...")
		time.Sleep(time.Second)
	}
	emit("Starting WCS2 installation now.")
}

func run(r *os.Root, mode, id string, fetch fetcher) (int, error) {
	if b, err := read(r, pending); err != nil {
		return 1, err
	} else if b != nil {
		return 1, fmt.Errorf("interrupted setup. Stop CS2 and review %s against your backup before clearing it", pending)
	}
	if mode == "admin" || mode == "admin-root" {
		role := "@wcs/admin"
		if mode == "admin-root" {
			role = "@css/root"
		}
		if ok, err := inspect(r, markers[0][1]); err != nil || !ok {
			return 1, fmt.Errorf("install CounterStrikeSharp first")
		}
		before, err := read(r, adminFile)
		if err != nil {
			return 1, err
		}
		if before != nil && len(before) == 0 {
			return 1, fmt.Errorf("review empty admins.json")
		}
		after, err := grantRole(before, id, role)
		if err != nil {
			return 1, err
		}
		if !bytes.Equal(before, after) {
			p := plan{root: r, config: adminFile, before: before, after: after}
			if err = p.begin(); err != nil {
				return 1, err
			}
			defer p.cleanup()
			if err = p.commit(false); err != nil {
				return 1, err
			}
		}
		saved, err := read(r, adminFile)
		if err != nil || !bytes.Equal(saved, after) {
			return 1, fmt.Errorf("could not verify admins.json after grant. Review before retrying")
		}
		notice("Verified", role, "for", id, "in admins.json.")
		return 10, nil
	}
	if mode != "install" && mode != "check" && mode != "repair" {
		return 1, fmt.Errorf("unknown operation")
	}
	done, err := inspect(r, complete)
	if err != nil {
		return 1, err
	}
	check := mode == "check" || mode == "install" && done
	var needed []int
	var report []string
	ps := packages()
	partial := false
	for i, p := range ps {
		n, err := present(r, i)
		if err != nil {
			return 1, err
		}
		if n == len(markers[i]) {
			report = append(report, fmt.Sprintf("[FOUND] %s component files present (version not verified)", strings.Split(p.Name, " ")[0]))
			continue
		}
		if n > 0 {
			partial = true
		}
		report = append(report, fmt.Sprintf("[MISSING] %s (%d/%d markers found)", p.Name, n, len(markers[i])))
		needed = append(needed, i)
	}
	before, err := read(r, cfg)
	if err != nil {
		return 1, err
	}
	after, err := workshop(before)
	if err != nil {
		return 1, err
	}
	ready := len(needed) == 0 && bytes.Equal(before, after)
	// Keep component messages together after noisy server startup logs.
	if mode == "install" && !done && !partial && !ready {
		countdown(notice)
	}
	for _, line := range report {
		notice(line)
	}
	if ready {
		notice("Files and Workshop registration present.")
		if mode == "install" {
			notice("NEXT: Run wcs_install_status in the server console to check loaded plugins.")
		} else if mode == "check" && id != "" {
			if !finishStatus(id, notice) {
				return 10, nil
			}
		}
		return 0, nil
	}
	if check || partial && mode != "repair" {
		notice("No changes. Check package versions and back up first. Run wcs_install_repair CONFIRM to fill missing files and register Workshop 3861001356.")
		return 10, nil
	}
	// Never fetch release metadata on routine starts, read-only checks or dependency-only repairs.
	if len(needed) > 0 && needed[len(needed)-1] == 3 {
		notice("Looking up the latest stable WCS2 Linux release ...")
		ps[3], err = latest()
		if err != nil {
			return 1, err
		}
	}
	p := plan{root: r, config: cfg, before: before, after: after}
	if err = p.begin(); err != nil {
		return 1, err
	}
	defer p.cleanup()
	stage, err := r.OpenRoot(p.stage)
	if err != nil {
		return 1, err
	}
	defer stage.Close()
	for _, i := range needed {
		pkg := ps[i]
		notice("Downloading", pkg.Name, "... keep CS2 running.")
		file, err := stage.OpenFile("download", os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			return 1, err
		}
		err = fetch(pkg, file)
		if err == nil {
			err = unpack(i, pkg, file, stage)
		}
		file.Close()
		if err != nil {
			return 1, fmt.Errorf("%s: %w", pkg.Name, err)
		}
		if err = stage.Remove("download"); err != nil {
			return 1, err
		}
		notice("[OK] SHA-256 and layout verified for", pkg.Name)
	}
	if before == nil {
		if defaults, err := read(stage, cfg); err != nil {
			return 1, err
		} else if defaults != nil {
			p.after, err = workshop(defaults)
			if err != nil {
				return 1, err
			}
		}
	}
	if err = p.validate(stage); err != nil {
		return 1, err
	}
	if err = p.commit(true); err != nil {
		return 1, err
	}
	noticef("Installed %d files. Workshop %s configured.\n", len(p.files), item)
	notice("NEXT: Stop and start CS2 in your hosting panel or console. A map change is insufficient. Load a map and run wcs_install_status.")
	return 10, nil
}
func (p *plan) begin() error {
	p.stage = fmt.Sprintf("%s/.stage-%d", home, time.Now().UnixNano())
	return p.root.Mkdir(p.stage, 0700)
}
func (p *plan) cleanup() {
	if _, err := p.root.Lstat(pending); errors.Is(err, fs.ErrNotExist) {
		p.root.RemoveAll(p.stage)
	}
}
