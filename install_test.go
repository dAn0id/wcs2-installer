package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestCountdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		count := 0
		countdown(func(args ...any) {
			if time.Since(start) != time.Duration(count)*time.Second {
				t.Fatalf("unexpected time for message %d", count)
			}
			expected := fmt.Sprintf("WCS2 Installation starts in %d seconds...", 10-count)
			if count == 9 {
				expected = "WCS2 Installation starts in 1 second..."
			}
			if count == 10 {
				expected = "Starting WCS2 installation now."
			}
			if got := strings.TrimSpace(fmt.Sprintln(args...)); got != expected {
				t.Fatalf("got %q, want %q", got, expected)
			}
			count++
		})
		if count != 11 || time.Since(start) != 10*time.Second {
			t.Fatal("incorrect countdown length")
		}
	})
}

func fixture(t *testing.T) *os.Root {
	t.Helper()
	r, e := os.OpenRoot(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { r.Close() })
	if e = r.MkdirAll(home, 0755); e != nil {
		t.Fatal(e)
	}
	return r
}
func put(t *testing.T, r *os.Root, name string, s string) {
	t.Helper()
	if err := r.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteFile(name, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestMountDownload(t *testing.T) {
	const prefix = "mm_extra_addons 3861001356\r\n"
	for _, v := range []string{"0", "false", "true", "1"} {
		input := prefix + "MM_addon_mount_download  \"" + v + "\" // keep\r\n"
		got, err := workshop([]byte(input))
		if err != nil || string(got) != prefix+"MM_addon_mount_download  \"1\" // keep\r\n" {
			t.Fatal(string(got), err)
		}
	}
	for _, v := range []string{"2", "0;quit", "0\nmm_addon_mount_download 1", "\"0"} {
		if _, err := workshop([]byte(prefix + "mm_addon_mount_download " + v)); err == nil {
			t.Fatal(v)
		}
	}
}
func TestWorkshop(t *testing.T) {
	for _, s := range []string{"", "mm_extra_addons \"12,53\" // test\r\nmm_client_extra_addons \"3861001356,22\"\r\n", "mm_extra_addons \"3861001356,3861001356\""} {
		a, e := workshop([]byte(s))
		if e != nil || strings.Count(string(a), item) != 1 || !strings.Contains(string(a), "mm_addon_mount_download 1") {
			t.Fatal(string(a), e)
		}
		if strings.Contains(s, "12,53") && !strings.Contains(string(a), "12,53,3861001356\" // test\r\nmm_client_extra_addons \"22\"") {
			t.Fatal(string(a))
		}
		b, e := workshop(a)
		if e != nil || !bytes.Equal(a, b) {
			t.Fatal("not idempotent")
		}
	}
	for _, s := range []string{"mm_extra_addons 1\nmm_extra_addons 2", "mm_extra_addons \"one\"", "mm_extra_addons 123;other"} {
		if _, e := workshop([]byte(s)); e == nil {
			t.Fatal(s)
		}
	}
}
func TestAdmin(t *testing.T) {
	id := "76561198000000000"
	for _, s := range []string{"", "1", "76561197960265728", "7656119800000000x", "76561198000000000;quit"} {
		if _, e := grant(nil, s); e == nil {
			t.Fatal(s)
		}
	}
	original := []byte(`{"owner":{"identity":"76561198000000000","flags":["@other/test"],"immunity":32}}`)
	b, e := grant(original, id)
	if e != nil || !bytes.Contains(b, []byte("@other/test")) || bytes.Count(b, []byte("@css/root")) != 1 || bytes.Count(b, []byte("@wcs/admin")) != 1 {
		t.Fatal(e, string(b))
	}
	c, e := grant(b, id)
	if e != nil || !bytes.Equal(b, c) {
		t.Fatal(e)
	}
	for _, s := range []string{`{"x":{},"x":{}}`, `{"x":{"identity":"76561198000000000","flags":3}}`, `null`} {
		if _, e := grant([]byte(s), id); e == nil {
			t.Fatal(s)
		}
	}
}
func TestUnsafePathsAndHash(t *testing.T) {
	for _, s := range []string{"/etc/passwd", "../bad", "addons/counterstrikesharp/../../bad", "addons/other.so", "bad\\file"} {
		if _, e := destination(0, packages()[0], s); e == nil {
			t.Fatal(s)
		}
	}
	r := fixture(t)
	for _, marker := range markers[3] {
		put(t, r, marker, "existing WCS2")
	}
	_, err := run(r, "install", "", func(p pkg, f *os.File) error { _, e := f.WriteString("truncated"); return e })
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatal(err)
	}
	if ok, _ := inspect(r, cfg); ok {
		t.Fatal("changed on failure")
	}
}
func TestRollbackAndInterruption(t *testing.T) {
	r := fixture(t)
	p := plan{root: r, files: []string{"a", "b"}}
	if e := p.begin(); e != nil {
		t.Fatal(e)
	}
	put(t, r, p.stage+"/a", "new")
	put(t, r, p.stage+"/b", "new")
	put(t, r, "b", "other")
	if e := p.commit(true); e == nil {
		t.Fatal("overwrite")
	}
	if _, e := r.Stat("a"); !os.IsNotExist(e) {
		t.Fatal("rollback failed")
	}
	if b, _ := r.ReadFile("b"); string(b) != "other" {
		t.Fatal("conflict lost")
	}
	put(t, r, pending, "interrupted")
	if _, e := run(r, "install", "", nil); e == nil {
		t.Fatal("ignored interruption")
	}
}
func TestSymlink(t *testing.T) {
	r := fixture(t)
	if err := r.Symlink("addons", "cfg"); err != nil {
		t.Skip(err)
	}
	if _, e := inspect(r, cfg); e == nil {
		t.Fatal("symlink accepted")
	}
}
func TestRealRelease(t *testing.T) {
	if os.Getenv("WCS_INTEGRATION") == "" {
		t.Skip("opt in to verified package downloads")
	}
	r := fixture(t)
	get := download
	if dir := os.Getenv("WCS_FIXTURE"); dir != "" {
		get = func(p pkg, f *os.File) error {
			for i, pin := range packages() {
				if pin == p || i == 3 && p.Prefix == pin.Prefix {
					src, e := os.Open(filepath.Join(dir, fmt.Sprint(i)))
					if e != nil {
						return e
					}
					defer src.Close()
					_, e = io.Copy(f, src)
					return e
				}
			}
			return fmt.Errorf("unknown package")
		}
	}
	if code, e := run(r, "check", "", nil); code != 10 || e != nil {
		t.Fatal(code, e)
	}
	if code, e := run(r, "install", "", get); code != 10 || e != nil {
		t.Fatal(code, e)
	}
	if code, e := run(r, "install", "", nil); code != 0 || e != nil {
		t.Fatal(code, e)
	}
	data, e := r.ReadFile(cfg)
	if e != nil || !bytes.Contains(data, []byte(item)) {
		t.Fatal(e)
	}
	if _, e = run(r, "admin-both", "76561198000000000", nil); e != nil {
		t.Fatal(e)
	}
	put(t, r, cfg, "mm_extra_addons \"44\" // keep")
	if e = r.Remove(markers[1][0]); e != nil {
		t.Fatal(e)
	}
	if code, e := run(r, "install", "", nil); code != 10 || e != nil {
		t.Fatal(code, e)
	}
	if code, e := run(r, "repair", "", get); code != 10 || e != nil {
		t.Fatal(code, e)
	}
	if code, e := run(r, "check", "", nil); code != 0 || e != nil {
		t.Fatal(code, e)
	}
	data, _ = r.ReadFile(cfg)
	if !strings.Contains(string(data), "44,3861001356\" // keep") {
		t.Fatal(string(data))
	}
}
