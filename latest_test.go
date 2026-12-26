package main

import (
	"strings"
	"testing"
)

func TestStableSelection(t *testing.T) {
	a := asset{"WCS2-v3.6.4-linux-x64.zip", "https://github.com/dAn0id/wcs2/releases/download/v3.6.4/WCS2-v3.6.4-linux-x64.zip", "sha256:" + strings.Repeat("a", 64), "uploaded", 25}
	r := release{Tag: "v3.6.4", Assets: []asset{a}}
	if p, e := selectStable(r); e != nil || p.URL != a.URL || p.SHA != a.Digest[7:] {
		t.Fatal(p, e)
	}
	for _, change := range []func(*release){
		func(r *release) { r.Tag = "v3.6.4-preview.1" },
		func(r *release) { r.Draft = true },
		func(r *release) { r.Prerelease = true },
		func(r *release) { r.Assets = nil },
		func(r *release) { r.Assets = append(r.Assets, a) },
		func(r *release) { r.Assets[0].Digest = "" },
		func(r *release) { r.Assets[0].URL = "https://example.com/other.zip" },
		func(r *release) { r.Assets[0].State = "starter" },
	} {
		bad := r
		bad.Assets = []asset{a}
		change(&bad)
		if _, err := selectStable(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
