package main

import (
	"bytes"
	"testing"
)

func TestRootGrant(t *testing.T) {
	id := "76561198000000000"
	if _, err := grantRole(nil, id, "@css/other"); err == nil {
		t.Fatal("unexpected permission")
	}
	b, err := grantRole(nil, id, "@css/root")
	if err != nil || bytes.Contains(b, []byte("@wcs/admin")) || !bytes.Contains(b, []byte("@css/root")) {
		t.Fatal(err, string(b))
	}
	again, err := grantRole(b, id, "@css/root")
	if err != nil || !bytes.Equal(again, b) {
		t.Fatal("duplicate grant")
	}
	both, err := grantRole(b, id, "@wcs/admin")
	if err != nil || !bytes.Contains(both, []byte("@css/root")) || !bytes.Contains(both, []byte("@wcs/admin")) {
		t.Fatal("lost existing permission")
	}
}

func TestRetire(t *testing.T) {
	r := fixture(t)
	put(t, r, installerVDF, "unknown")
	put(t, r, installerBin+"/wcs2-setup", "helper")
	put(t, r, home+"/backup-test", "backup")
	if retire(r) == nil {
		t.Fatal("removed unknown VDF")
	}
	if _, err := r.Stat(installerBin + "/wcs2-setup"); err != nil {
		t.Fatal(err)
	}
	put(t, r, installerVDF, installerBin+"/wcs2_installer")
	if err := retire(r); err != nil {
		t.Fatal(err)
	}
	if b, err := r.ReadFile(home + "/backup-test"); err != nil || string(b) != "backup" {
		t.Fatal("lost backup")
	}
}
