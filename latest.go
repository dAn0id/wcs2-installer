package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const latestURL = "https://api.github.com/repos/dAn0id/wcs2/releases/latest"

type release struct {
	Tag        string  `json:"tag_name"`
	Draft      bool    `json:"draft"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}
type asset struct {
	Name   string
	URL    string `json:"browser_download_url"`
	Digest string
	State  string
	Size   int64
}

func selectStable(r release) (pkg, error) {
	if r.Draft || r.Prerelease || !regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(r.Tag) {
		return pkg{}, fmt.Errorf("expected a stable WCS2 release")
	}
	filename := "WCS2-" + r.Tag + "-linux-x64.zip"
	url := "https://github.com/dAn0id/wcs2/releases/download/" + r.Tag + "/" + filename
	var result pkg
	for _, a := range r.Assets {
		if a.Name != filename {
			continue
		}
		if result.URL != "" || a.URL != url || a.State != "uploaded" || a.Size <= 0 || a.Size > 128<<20 || !regexp.MustCompile(`^sha256:[a-f0-9]{64}$`).MatchString(a.Digest) {
			return pkg{}, fmt.Errorf("invalid or ambiguous WCS2 release asset. Check the official release")
		}
		result = pkg{"WCS2 " + r.Tag, url, strings.TrimPrefix(a.Digest, "sha256:"), css + "plugins/"}
	}
	if result.URL == "" {
		return pkg{}, fmt.Errorf("missing %s. Retry after the release finishes", filename)
	}
	return result, nil
}
func latest() (pkg, error) {
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, latestURL, nil)
	if err != nil {
		return pkg{}, err
	}
	// GitHub-hosted CI runners share anonymous rate limits. The Metamod
	// launcher passes only PATH. Never forward CI credentials to downloads.
	if token := os.Getenv("WCS_CI_RELEASE_TOKEN"); token != "" && os.Getenv("GITHUB_ACTIONS") == "true" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return pkg{}, fmt.Errorf("check HTTPS access to api.github.com: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return pkg{}, fmt.Errorf("GitHub release lookup returned HTTP %d. Check API access and rate limits, then retry", resp.StatusCode)
	}
	var r release
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || json.Unmarshal(body, &r) != nil {
		return pkg{}, fmt.Errorf("invalid WCS2 release metadata")
	}
	return selectStable(r)
}
