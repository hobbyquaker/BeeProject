package main

// What a person has looked at and decided. Everything else is read from the dependencies.

// rule is about one licence file of a dependency.
type rule struct {
	// sha256 of the file that was looked at: another content has to be looked at again. Needed for
	// files that list third parties, because a new one in them would go unnoticed otherwise.
	sha256 string
	// skip leaves the file out, for the reason given.
	skip string
	// unlessLinked are packages (with everything below them) that make skip wrong once they are used.
	unlessLinked []string
}

// goRules by module path and file name.
var goRules = map[string]map[string]rule{
	"github.com/cyphar/filepath-securejoin": {
		"LICENSE.MPL-2.0": {
			skip:         "only for pathrs-lite, which is not used",
			unlessLinked: []string{"github.com/cyphar/filepath-securejoin/pathrs-lite"},
		},
		"COPYING.md": {
			skip:         "says which file has which licence; the used ones are all BSD-3-Clause",
			unlessLinked: []string{"github.com/cyphar/filepath-securejoin/pathrs-lite"},
		},
	},
	"modernc.org/libc": {
		// Go, musl, go-netdb and nixpkgs: BSD-3-Clause and MIT.
		"LICENSE-3RD-PARTY.md": {sha256: "f597097efe3d97021f89170746bd3a0fb9a8b6fb26b82043ed68a4e0283bee6c"},
	},
	"modernc.org/memory": {
		"LICENSE-LOGO": {skip: "the address of a picture in the module's README"},
	},
	"modernc.org/sqlite": {
		// Its section 1 names what is linked: SQLite (LICENSE-SQLITE), sqlite-vec and modules that are
		// listed here on their own. The rest is tests and tools.
		"LICENSE-3RD-PARTY.md": {sha256: "f4a00ade8f4057ab0ea49097d9c459df8559fcf10ca78da0c950343fb7428d37", skip: "names nothing linked that is not listed on its own"},
		"LICENSE-SQLITE_VEC": {
			skip:         "only for the package vec, which is not used",
			unlessLinked: []string{"modernc.org/sqlite/vec"},
		},
	},
}

// npmRule is about one npm package.
type npmRule struct {
	// choose is the licence taken where the package offers several; file is the one with its text.
	choose, file string
	// cut ends the licence file at this line: what follows is about code that is not shipped.
	cut string
	// contains are packages whose code is inside the published files of this one, so that the bundler
	// does not see them.
	contains []string
}

var npmRules = map[string]npmRule{
	"@dagrejs/dagre": {contains: []string{"node_modules/@dagrejs/graphlib"}},
	"dompurify":      {choose: "Apache-2.0", file: "LICENSE"},
	// Only Vite's own small helper for loading parts is in the bundle.
	"vite": {cut: "# Licenses of bundled dependencies"},
}
