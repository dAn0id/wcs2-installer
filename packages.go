package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

//go:embed packages.json
var manifest []byte

type pkg struct{ Name, URL, SHA, Prefix string }

const css = "addons/counterstrikesharp/"
const cfg = "cfg/multiaddonmanager/multiaddonmanager.cfg"
const item = "3861001356"
const adminFile = css + "configs/admins.json"

var markers = [][]string{
	{"addons/metamod/counterstrikesharp.vdf", css + "bin/linuxsteamrt64/counterstrikesharp.so", css + "api/CounterStrikeSharp.API.dll", css + "dotnet/host/fxr/10.*/libhostfxr.so", css + "dotnet/shared/Microsoft.NETCore.App/10.*/libcoreclr.so"},
	{css + "shared/CS2MenuManager/CS2MenuManager.dll", css + "shared/CS2MenuManager/config.toml"},
	{"addons/metamod/multiaddonmanager.vdf", "addons/multiaddonmanager/bin/multiaddonmanager.so"},
	{css + "plugins/WCS2/WCS2.dll", css + "plugins/WCS2/libe_sqlite3.so", css + "plugins/WCS2/defaults/configs/wcs.json"},
}

func packages() []pkg {
	var p []pkg
	if json.Unmarshal(manifest, &p) != nil || len(p) != len(markers)-1 {
		panic("invalid built-in manifest")
	}
	return append(p, pkg{Name: "WCS2", Prefix: css + "plugins/"})
}
func download(p pkg, dest *os.File) error {
	client := http.Client{Timeout: 4 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 6 {
			return fmt.Errorf("unsafe redirect")
		}
		return nil
	}}
	resp, err := client.Get(p.URL)
	if err != nil {
		return fmt.Errorf("download failed for %s. Check HTTPS access to GitHub and CA certificates", p.Name)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s returned HTTP %d. Check host access to GitHub", p.Name, resp.StatusCode)
	}
	_, err = io.Copy(dest, io.LimitReader(resp.Body, 128<<20))
	return err
}
func verify(f *os.File, p pkg) error {
	if _, err := f.Seek(0, 0); err != nil {
		return err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != p.SHA {
		return fmt.Errorf("SHA-256 mismatch for %s. Obtain a current installer from the official release", p.Name)
	}
	_, err := f.Seek(0, 0)
	return err
}
func destination(i int, p pkg, name string) (string, error) {
	if strings.ContainsAny(name, "\\:\x00\r\n") || path.IsAbs(name) || path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") {
		return "", fmt.Errorf("unsafe archive entry %q", name)
	}
	if i == 1 && !strings.HasPrefix(name, "shared/CS2MenuManager/") {
		return "", nil
	}
	dst := p.Prefix + name
	ok := []bool{
		strings.HasPrefix(dst, css) || dst == markers[0][0],
		strings.HasPrefix(dst, css+"shared/CS2MenuManager/"),
		dst == cfg || dst == markers[2][0] || dst == markers[2][1],
		strings.HasPrefix(dst, css+"plugins/WCS2/"),
	}
	if !ok[i] || dst == adminFile {
		return "", fmt.Errorf("unexpected package entry %q", dst)
	}
	return dst, nil
}
func unpack(i int, p pkg, f *os.File, stage *os.Root) error {
	if err := verify(f, p); err != nil {
		return err
	}
	remaining := int64(512 << 20)
	save := func(name string, r io.Reader) error {
		dst, err := destination(i, p, name)
		if err != nil || dst == "" {
			return err
		}
		if err = stage.MkdirAll(path.Dir(dst), 0755); err != nil {
			return err
		}
		out, err := stage.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(r, remaining+1))
		remaining -= n
		if err == nil {
			err = out.Sync()
		}
		ce := out.Close()
		if remaining < 0 {
			return fmt.Errorf("unpacked size limit exceeded")
		}
		if err != nil {
			return err
		}
		return ce
	}
	if strings.HasSuffix(p.URL, ".zip") {
		info, err := f.Stat()
		if err != nil {
			return err
		}
		z, err := zip.NewReader(f, info.Size())
		if err != nil {
			return err
		}
		for _, e := range z.File {
			if e.FileInfo().IsDir() {
				continue
			}
			if !e.Mode().IsRegular() {
				return fmt.Errorf("unexpected ZIP link")
			}
			r, err := e.Open()
			if err != nil {
				return err
			}
			err = save(e.Name, r)
			r.Close()
			if err != nil {
				return err
			}
		}
	} else {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer gz.Close()
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if h.Typeflag == tar.TypeDir {
				continue
			}
			if h.Typeflag != tar.TypeReg {
				return fmt.Errorf("unexpected TAR link")
			}
			if err = save(h.Name, tr); err != nil {
				return err
			}
		}
	}
	n, err := present(stage, i)
	if err != nil {
		return err
	}
	if n != len(markers[i]) {
		return fmt.Errorf("incomplete package %s", p.Name)
	}
	return nil
}
