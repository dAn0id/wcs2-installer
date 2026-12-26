package main

import (
	"fmt"
	"os"
	"syscall"
)

func main() {
	if len(os.Args) != 4 || os.Geteuid() == 0 {
		notice("STOP. Run CS2 as an unprivileged user via Metamod. Check host settings.")
		os.Exit(1)
	}
	code, err := start()
	if err != nil {
		noticef("STOP. %q\n[WCS2 Setup] NEXT: correct the reported problem, check permissions and space, then run wcs_install_check. Do not restart into a partial installation.\n", err)
		os.Exit(1)
	}
	os.Exit(code)
}
func start() (int, error) {
	r, err := os.OpenRoot(os.Args[1])
	if err != nil {
		return 1, err
	}
	defer r.Close()
	for _, s := range []string{"gameinfo.gi", home + "/bin/linuxsteamrt64/wcs2_installer.so"} {
		if ok, e := inspect(r, s); e != nil || !ok {
			return 1, fmt.Errorf("check game/csgo root and installer path %s", s)
		}
	}
	dir, err := r.Open(home)
	if err != nil {
		return 1, err
	}
	defer dir.Close()
	if err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return 1, fmt.Errorf("cannot acquire exclusive installation lock. Check other instances and filesystem support")
	}
	mode := os.Args[2]
	code, err := run(r, mode, os.Args[3], download)
	if err == nil && code == 10 && (mode == "admin" || mode == "admin-root") {
		if cleanupErr := retire(r); cleanupErr != nil {
			noticef("Admin saved. Installer cleanup incomplete (%q). Stop CS2 and remove the installer VDF and binaries manually. Preserve backups.\n", cleanupErr)
		} else {
			notice("Installer removed from disk. Backups are preserved.")
		}
		notice("NEXT: Fully restart CS2 to unload the installer and activate permissions. Join and test !wcsadmin.")
	}
	return code, err
}
