package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func workshop(raw []byte) ([]byte, error) {
	if bytes.IndexByte(raw, 0) >= 0 || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return nil, fmt.Errorf("save %s as UTF-8 without BOM", cfg)
	}
	nl := "\n"
	if bytes.Contains(raw, []byte("\r\n")) {
		nl = "\r\n"
	}
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	const mount = "mm_addon_mount_download"
	for _, key := range []string{"mm_client_extra_addons", "mm_extra_addons", mount} {
		pattern := regexp.MustCompile(`(?i)^([ \t]*` + key + `[ \t]+)("[0-9, \t]*"|[0-9,]+)([ \t]*(?://.*)?)$`)
		if key == mount {
			pattern = regexp.MustCompile(`(?i)^([ \t]*mm_addon_mount_download[ \t]+)("(?:[01]|true|false)"|[01]|true|false)([ \t]*(?://.*)?)$`)
		}
		seen := false
		for i, l := range lines {
			cmd := strings.ToLower(strings.SplitN(l, "//", 2)[0])
			if !regexp.MustCompile(`\b` + key + `\b`).MatchString(cmd) {
				continue
			}
			m := pattern.FindStringSubmatch(l)
			if seen || m == nil {
				return nil, fmt.Errorf("review duplicate or ambiguous %s in %s", key, cfg)
			}
			seen = true
			if key == mount {
				value := "1"
				if strings.HasPrefix(m[2], "\"") {
					value = "\"1\""
				}
				lines[i] = m[1] + value + m[3]
				continue
			}
			var ids []string
			hits := 0
			for _, s := range strings.Split(strings.Trim(m[2], "\""), ",") {
				id := strings.TrimSpace(s)
				if id == "" {
					continue
				}
				if _, err := strconv.ParseUint(id, 10, 64); err != nil {
					return nil, fmt.Errorf("invalid addon ID in %s", cfg)
				}
				if id == item {
					hits++
				} else {
					ids = append(ids, id)
				}
			}
			wanted := 0
			if key == "mm_extra_addons" {
				wanted = 1
				ids = append(ids, item)
			}
			if hits != wanted {
				lines[i] = m[1] + "\"" + strings.Join(ids, ",") + "\"" + m[3]
			}
		}
		if !seen && key != "mm_client_extra_addons" {
			if lines[len(lines)-1] != "" {
				lines = append(lines, "")
			}
			lines[len(lines)-1] = key + " \"" + item + "\""
			if key == mount {
				lines[len(lines)-1] = mount + " 1"
			}
			lines = append(lines, "")
		}
	}
	return []byte(strings.Join(lines, nl)), nil
}

// Refuse ambiguous JSON rather than silently discarding an existing permission.
func unique(d *json.Decoder) error {
	tok, err := d.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') && tok != json.Delim('[') {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if tok == json.Delim('{') {
			k, e := d.Token()
			if e != nil {
				return e
			}
			s := strings.ToLower(k.(string))
			if seen[s] {
				return fmt.Errorf("duplicate admin property %q", s)
			}
			seen[s] = true
		}
		if err = unique(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
func grant(raw []byte, id string) ([]byte, error) {
	n, err := strconv.ParseUint(id, 10, 64)
	if err != nil || len(id) != 17 || n <= 76561197960265728 || n > 76561202255233023 {
		return nil, fmt.Errorf("use an individual SteamID64, e.g. from the Steam profile URL")
	}
	if raw == nil {
		raw = []byte("{}")
	}
	var users map[string]map[string]json.RawMessage
	if err = unique(json.NewDecoder(bytes.NewReader(raw))); err != nil {
		return nil, err
	}
	if json.Unmarshal(raw, &users) != nil || users == nil {
		return nil, fmt.Errorf("review admins.json. Expected a JSON object")
	}
	key := "WCS2-" + id
	var match map[string]json.RawMessage
	for name, u := range users {
		var identity string
		if u == nil || json.Unmarshal(u["identity"], &identity) != nil || identity == "" {
			return nil, fmt.Errorf("review identity in admins.json")
		}
		if identity == id {
			if match != nil {
				return nil, fmt.Errorf("duplicate identity in admins.json")
			}
			match = u
		} else if strings.EqualFold(name, key) {
			return nil, fmt.Errorf("conflicting admin record")
		}
	}
	if match == nil {
		match = map[string]json.RawMessage{"identity": json.RawMessage("\"" + id + "\"")}
		users[key] = match
	}
	var flags []string
	if f, ok := match["flags"]; ok && (json.Unmarshal(f, &flags) != nil || flags == nil) {
		return nil, fmt.Errorf("review flags in admins.json")
	}
	for k := range match {
		if strings.EqualFold(k, "flags") && k != "flags" {
			return nil, fmt.Errorf("review flags casing in admins.json")
		}
	}
	old := len(flags)
	for _, flag := range []string{"@wcs/admin", "@css/root"} {
		if !slices.Contains(flags, flag) {
			flags = append(flags, flag)
		}
	}
	if len(flags) == old {
		return raw, nil
	}
	match["flags"], _ = json.Marshal(flags)
	return json.MarshalIndent(users, "", "  ")
}
