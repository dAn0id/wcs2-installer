package main

import (
	"bytes"
	"testing"
)

func TestBothGrants(t *testing.T) {
	id := "76561198000000000"
	for _, existing := range []string{"@wcs/admin", "@css/root", "@other/test"} {
		raw := []byte("{\"owner\":{\"identity\":\"" + id + "\",\"flags\":[\"" + existing + "\"],\"immunity\":32}}")
		b, err := grant(raw, id)
		if err != nil || bytes.Count(b, []byte("@wcs/admin")) != 1 || bytes.Count(b, []byte("@css/root")) != 1 || !bytes.Contains(b, []byte(existing)) || !bytes.Contains(b, []byte("32")) {
			t.Fatal(err, string(b))
		}
		again, err := grant(b, id)
		if err != nil || !bytes.Equal(again, b) {
			t.Fatal("duplicate grant")
		}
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
