package main

import (
	"fmt"
	"os"
	"strings"
)

const installerVDF = "addons/metamod/wcs2_installer.vdf"
const installerBin = home + "/bin/linuxsteamrt64"

// Linux keeps the running helper and loaded module mapped until exit.
// Only unlink known installer files. Never recursively remove backups or user files.
func retire(r *os.Root) error {
	vdf, err := read(r, installerVDF)
	if err != nil {
		return err
	}
	if vdf != nil && !strings.Contains(string(vdf), installerBin+"/wcs2_installer") {
		return fmt.Errorf("unexpected installer VDF")
	}
	files := []string{installerVDF, installerBin + "/wcs2_installer.so", installerBin + "/wcs2-setup", complete}
	for _, f := range files {
		if _, err := inspect(r, f); err != nil {
			return err
		}
	}
	for _, f := range files {
		if err := r.Remove(f); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	for _, dir := range []string{installerBin, home + "/bin", home} {
		_ = r.Remove(dir)
	}
	return nil
}
