package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// allowed are the licences a dependency may have: all of them can be combined with the
// AGPL-3.0-only of BeeProject and ask for no more than this document gives. MPL-2.0 has a condition
// of its own, see collectGo and collectNPM.
var allowed = []string{"Apache-2.0", "BSD-2-Clause", "BSD-3-Clause", "ISC", "MIT", "MPL-2.0", "OFL-1.1", "public domain"}

var (
	spaces = regexp.MustCompile(`[\s*#>/]+`)
	quotes = strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'", "``", `"`, "''", `"`)
	// The MPL names the GPL as a "secondary license"; that does not put anything under the GPL.
	mplSecondary = regexp.MustCompile(`"secondary license" means .*? any later versions of those licenses`)
)

// marks are phrases that identify a licence text, compared in lower case with single spaces.
var marks = []struct {
	id  string
	all []string
}{
	{"Apache-2.0", []string{"apache license", "version 2.0, january 2004"}},
	{"MPL-2.0", []string{"mozilla public license", "each contributor hereby grants you a world-wide, royalty-free"}},
	{"OFL-1.1", []string{"sil open font license version 1.1", "neither the font software nor any of its individual components"}},
	{"MIT", []string{"permission is hereby granted, free of charge, to any person obtaining a copy", "the above copyright notice and this permission notice"}},
	{"ISC", []string{"distribute this software for any purpose with or without fee is hereby granted, provided that the above copyright notice and this permission notice appear in all copies"}},
	{"public domain", []string{"dedicated to the public domain"}},
	{"public domain", []string{"this is free and unencumbered software released into the public domain"}},
}

// refused are phrases of terms that are not on the list, also when they stand next to one that is.
var refused = []string{
	"gnu general public license", "gnu lesser general public license", "gnu library general public license",
	"gnu affero general public license", "server side public license", "business source license",
	"commons clause", "creative commons", "eclipse public license", "common development and distribution license",
	"all advertising materials mentioning", "shall be used for good, not evil", "elastic license",
}

// classify names the licences whose texts a file contains, sorted. A text it does not know, or one
// with terms that are not allowed, is an error: a person has to look at it.
func classify(text string) ([]string, error) {
	t := spaces.ReplaceAllString(quotes.Replace(strings.ToLower(text)), " ")
	t = mplSecondary.ReplaceAllString(t, "")
	for _, phrase := range refused {
		if strings.Contains(t, phrase) {
			return nil, fmt.Errorf("has terms that are not on the list of allowed licences (%q)", phrase)
		}
	}
	var found []string
	for _, m := range marks {
		if !slices.ContainsFunc(m.all, func(phrase string) bool { return !strings.Contains(t, phrase) }) {
			found = append(found, m.id)
		}
	}
	// The BSD licences differ by the clause about names; a file can hold both.
	for _, part := range strings.Split(t, "redistribution and use in source and binary forms")[1:] {
		if !strings.Contains(part, "redistributions in binary form must reproduce the above copyright notice") {
			continue
		}
		conditions, _, _ := strings.Cut(part, "this software is provided")
		if strings.Contains(conditions, "endorse or promote products") {
			found = append(found, "BSD-3-Clause")
		} else {
			found = append(found, "BSD-2-Clause")
		}
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("is no licence text this program knows")
	}
	return sorted(found), nil
}

func sorted(ids []string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

var spdxWords = regexp.MustCompile(`[A-Za-z0-9.+-]+`)

// covered reports whether an SPDX expression (a header, a package.json) is met by the licences
// found: every one of them without "OR", at least one with it.
func covered(expression string, found []string) bool {
	choice := strings.Contains(expression, " OR ")
	for _, id := range spdxWords.FindAllString(expression, -1) {
		if id == "OR" || id == "AND" {
			continue
		}
		if slices.Contains(found, id) == choice {
			return choice
		}
	}
	return !choice
}
