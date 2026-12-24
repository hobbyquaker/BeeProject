package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	mit = "Copyright (c) 2026 Somebody\n\nPermission is hereby granted, free of charge, to any person\nobtaining a copy of this software …\n" +
		"The above copyright notice and this permission notice shall be included in all copies"
	isc = "ISC License\n\nPermission to use, copy, modify, and/or distribute this software for any\npurpose with or without fee is hereby granted, " +
		"provided that the above\ncopyright notice and this permission notice appear in all copies."
	bsd2 = "Copyright (c) 2026 Somebody\nRedistribution and use in source and binary forms, with or without modification, are permitted\n" +
		" * Redistributions in binary form must reproduce the above copyright\n *  notice, this list\n\nTHIS SOFTWARE IS PROVIDED BY …"
	bsd3 = "Redistribution and use in source and binary forms, with or without modification\n" +
		"2. Redistributions in binary form must reproduce the above copyright notice\n3. Neither the name of X nor the names of its contributors may be used to endorse or\n   promote products\nTHIS SOFTWARE IS PROVIDED"
)

func TestClassify(t *testing.T) {
	own, err := os.ReadFile("../../../LICENSE")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, text, want string // want "" for an error
	}{
		{"mit", mit, "MIT"},
		{"isc", isc, "ISC"},
		{"bsd2", bsd2, "BSD-2-Clause"},
		{"bsd3", bsd3, "BSD-3-Clause"},
		{"several", isc + "\n---\n" + mit + "\n" + bsd2 + "\n" + bsd3 + bsd3, "BSD-2-Clause BSD-3-Clause ISC MIT"},
		{"unknown", "All rights reserved. Ask us.", ""},
		{"empty", "", ""},
		{"only the name", "MIT", ""},
		{"agpl", string(own), ""},
		{"bsd4", strings.Replace(bsd3, "3. Neither", "3. All advertising materials mentioning features must say so. 4. Neither", 1), ""},
		{"next to something else", mit + "\nLicensed under the GNU General\nPublic License as well.", ""},
		{"no notice asked for (0BSD)", "Permission to use, copy, modify, and/or distribute this software for any purpose with or without fee is hereby granted.", ""},
	} {
		got, err := classify(c.text)
		if (err != nil) != (c.want == "") || strings.Join(got, " ") != c.want {
			t.Errorf("%s: got %v, %v, want %q", c.name, got, err, c.want)
		}
	}
}

func TestCovered(t *testing.T) {
	found := []string{"BSD-3-Clause", "MIT"}
	for expression, want := range map[string]bool{
		"MIT": true, "BSD-3-Clause AND MIT": true, "(MPL-2.0 OR MIT)": true,
		"Apache-2.0": false, "MIT AND Apache-2.0": false, "GPL-2.0-only OR Apache-2.0": false, "SEE LICENSE IN x": false,
	} {
		if got := covered(expression, found); got != want {
			t.Errorf("%s: %v", expression, got)
		}
	}
}

// write puts files into a temporary folder; names are slash paths.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestGoComponent(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string // the licences, or a part of the error after "!"
	}{
		{"plain", map[string]string{"LICENSE": mit, "NOTICE": "By us", "license.go": "package x"}, "MIT"},
		{"a part with its own", map[string]string{"LICENSE": mit, "sub/deep/COPYING.txt": bsd3, "other/LICENSE": "secret"}, "BSD-3-Clause MIT"},
		{"none", map[string]string{"README": "hi", "NOTICE": "By us"}, "!has no licence file"},
		{"not allowed", map[string]string{"LICENSE": "GNU General Public License"}, "!not on the list"},
		{"unread third parties", map[string]string{"LICENSE": mit, "LICENSE-3RD-PARTY.md": mit}, "!lists third parties"},
		{"a file under something else", map[string]string{"LICENSE": mit, "sub/deep/x.go": "// SPDX-License-Identifier: GPL-2.0-only\npackage deep"}, "!x.go is under GPL-2.0-only"},
	} {
		dir := write(t, c.files)
		pkg := goPackage{ImportPath: "example.org/m/sub/deep", Dir: filepath.Join(dir, "sub", "deep")}
		if err := os.MkdirAll(pkg.Dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, ok := c.files["sub/deep/x.go"]; ok {
			pkg.GoFiles = []string{"x.go"}
		}
		got, err := goComponent(goModule{Path: "example.org/m", Version: "v1.0.0", Dir: dir}, []goPackage{pkg})
		if want, bad := strings.CutPrefix(c.want, "!"); bad {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %v, want %q", c.name, err, want)
			}
		} else if err != nil || strings.Join(got.licenses, " ") != want {
			t.Errorf("%s: %v, %v, want %q", c.name, got.licenses, err, want)
		}
	}
	if _, err := goComponent(goModule{Path: "x", Dir: write(t, map[string]string{"LICENSE": mit}), Replace: &struct{ Path string }{"../x"}}, nil); err == nil {
		t.Error("a replaced module was accepted")
	}
}

func TestNPMComponent(t *testing.T) {
	mpl := "Mozilla Public License Version 2.0\nEach Contributor hereby grants You a world-wide, royalty-free, …"
	for _, c := range []struct{ name, json, license, want string }{
		{"plain", `{"name":"a","version":"1.0.0","license":"MIT"}`, mit, "MIT"},
		{"not declared", `{"name":"a","version":"1.0.0"}`, isc, "ISC"},
		{"declared differently", `{"name":"a","version":"1.0.0","license":"Apache-2.0"}`, mit, "!package.json says Apache-2.0"},
		{"a choice", `{"name":"a","version":"1.0.0","license":"(MIT OR Apache-2.0)"}`, mit, "!choose one"},
		{"mpl in the bundle", `{"name":"a","version":"1.0.0","license":"MPL-2.0"}`, mpl, "!unmodified files only"},
		{"no licence file", `{"name":"a","version":"1.0.0","license":"MIT"}`, "", "!has no licence file"},
	} {
		files := map[string]string{"package.json": c.json}
		if c.license != "" {
			files["license.md"] = c.license
		}
		got, err := npmComponent(write(t, files))
		if want, bad := strings.CutPrefix(c.want, "!"); bad {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %v, want %q", c.name, err, want)
			}
		} else if err != nil || strings.Join(got.licenses, " ") != want {
			t.Errorf("%s: %v, %v, want %q", c.name, got.licenses, err, want)
		}
	}
}

func TestRender(t *testing.T) {
	part := func(name, version, text string) component {
		return component{name: name, version: version, kind: kindGo, source: "https://" + name, licenses: []string{"MIT"}, files: []file{{"LICENSE", text}}}
	}
	old := render("own\r\n", []component{part("b", "v1", mit), part("a", "v1", mit+"\n"), part("c", "v1", "other\n"+sectionRule+"\nMIT")})
	if strings.Count(old, "\n"+sectionRule+"\n") != 3 || !strings.Contains(old, "\na v1 (Go module)\n    https://a\nb v1 (Go module)\n    https://b\nLicence: MIT\n") {
		t.Errorf("not grouped by text:\n%s", old)
	}
	changed := render("own", []component{part("b", "v2", mit), part("a", "v1", mit), part("c", "v1", "other")})
	if got := difference(old, changed); !slices.Equal(strings.Split(got, "\n"), []string{"  - b v1 (Go module)", "  + b v2 (Go module)"}) {
		t.Errorf("difference: %q", got)
	}
}
