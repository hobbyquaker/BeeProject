// Package wiki is the wiki of the instance: markdown pages in a git repository that this
// package manages with go-git, no git executable needed (docs/api.md, Wiki; decision D-23).
//
// The repository is the truth and is bare: there is no working copy that could disagree with
// it. A change builds the new files as git objects, writes the commit and then moves the
// branch to it in one atomic rename. A crash at any moment leaves either the old or the new
// state. SQLite holds an index of the repository (internal/store/wiki.go) that is brought up to
// date after every commit and rebuilt whenever it does not match.
//
// The layout is made for people who clone it:
//
//	haus.md                 the page "haus": "# Title", a blank line, the text
//	haus/heizung.md         its child page
//	haus/.order             the order of the child pages, one name per line
//	.order                  the order of the top-level pages
//	_media/kessel-1a2b3c4d5e6f.jpg   uploaded files
//
// Links in the files are relative, so they work in any git web interface; links.go translates
// them from and to the URLs of the application.
package wiki
