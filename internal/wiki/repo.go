package wiki

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	git "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
)

const defaultBranch = plumbing.ReferenceName("refs/heads/main")

// Author is who a commit is attributed to.
type Author struct {
	Name  string
	Email string
}

var systemAuthor = Author{Name: "BeeProject", Email: "beeproject@localhost"}

// repo is the bare git repository: snapshots of files in, commits out. It knows nothing of
// pages. go-git's object storage is not safe for concurrent use, hence the lock.
type repo struct {
	dir    string
	branch plumbing.ReferenceName

	mu  sync.Mutex
	git *git.Repository
}

// openRepo opens the repository in dir. If dir does not exist or is empty, a new repository
// whose first commit holds the given files appears there, complete or not at all.
func openRepo(dir string, first map[string][]byte, message string) (*repo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("wiki repository: %w", err)
	}
	if len(entries) == 0 {
		if err := createRepo(dir, first, message); err != nil {
			return nil, fmt.Errorf("create the wiki repository: %w", err)
		}
	}
	return openExisting(dir)
}

func openExisting(dir string) (*repo, error) {
	g, err := git.PlainOpen(dir)
	if err != nil {
		return nil, fmt.Errorf("open the wiki repository %s: %w", dir, err)
	}
	cfg, err := g.Config()
	if err != nil {
		return nil, fmt.Errorf("open the wiki repository %s: %w", dir, err)
	}
	if !cfg.Core.IsBare {
		return nil, fmt.Errorf("the wiki repository %s has a working copy; it must be a bare one (git clone --bare)", dir)
	}
	head, err := g.Reference(plumbing.HEAD, false)
	if err != nil {
		return nil, fmt.Errorf("open the wiki repository %s: %w", dir, err)
	}
	if head.Type() != plumbing.SymbolicReference {
		return nil, fmt.Errorf("the wiki repository %s is not on a branch", dir)
	}
	return &repo{dir: dir, branch: head.Target(), git: g}, nil
}

func createRepo(dir string, first map[string][]byte, message string) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".wiki-new-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) // gone already when all went well
	if _, err := git.PlainInitWithOptions(tmp, &git.PlainInitOptions{
		InitOptions: git.InitOptions{DefaultBranch: defaultBranch}, Bare: true,
	}); err != nil {
		return err
	}
	r, err := openExisting(tmp)
	if err != nil {
		return err
	}
	files := snapshot{}
	for name, content := range first {
		if files[name], err = r.addBlob(content); err != nil {
			return err
		}
	}
	if _, err := r.commit(plumbing.ZeroHash, files, message, systemAuthor); err != nil {
		return err
	}
	if err := os.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) { // an empty one
		return err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return err
	}
	return syncPath(parent)
}

// file is a file of a snapshot.
type file struct {
	hash plumbing.Hash
	mode filemode.FileMode
}

// snapshot is the complete content of a commit: file path → file.
type snapshot map[string]file

func (s snapshot) clone() snapshot {
	c := make(snapshot, len(s)+4)
	for k, v := range s {
		c[k] = v
	}
	return c
}

func (s snapshot) equal(o snapshot) bool {
	if len(s) != len(o) {
		return false
	}
	for k, v := range s {
		if w, ok := o[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// head returns the commit the branch points to.
func (r *repo) head() (plumbing.Hash, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ref, err := r.git.Reference(r.branch, true)
	if errors.Is(err, plumbing.ErrReferenceNotFound) {
		return plumbing.ZeroHash, nil // a repository without commits
	}
	if err != nil {
		return plumbing.ZeroHash, fmt.Errorf("wiki repository: read %s: %w", r.branch, err)
	}
	return ref.Hash(), nil
}

// commitInfo is a commit without its files.
type commitInfo struct {
	hash    plumbing.Hash
	parent  plumbing.Hash // the first one; zero for the first commit
	message string
	author  Author
	when    time.Time
}

func (r *repo) commitInfo(h plumbing.Hash) (commitInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, err := r.git.CommitObject(h)
	if err != nil {
		return commitInfo{}, fmt.Errorf("wiki commit %s: %w", h, err)
	}
	info := commitInfo{hash: h, message: c.Message, author: Author{c.Author.Name, c.Author.Email}, when: c.Author.When}
	if len(c.ParentHashes) > 0 {
		info.parent = c.ParentHashes[0]
	}
	return info, nil
}

// snapshotAt returns the files of a commit (of none for the zero hash).
func (r *repo) snapshotAt(commit plumbing.Hash) (snapshot, error) {
	files := snapshot{}
	if commit.IsZero() {
		return files, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	c, err := r.git.CommitObject(commit)
	if err != nil {
		return nil, fmt.Errorf("wiki commit %s: %w", commit, err)
	}
	if err := r.readTree(c.TreeHash, "", files); err != nil {
		return nil, fmt.Errorf("wiki commit %s: %w", commit, err)
	}
	return files, nil
}

func (r *repo) readTree(h plumbing.Hash, prefix string, into snapshot) error {
	t, err := r.git.TreeObject(h)
	if err != nil {
		return err
	}
	for _, e := range t.Entries {
		if e.Mode == filemode.Dir {
			if err := r.readTree(e.Hash, prefix+e.Name+"/", into); err != nil {
				return err
			}
			continue
		}
		into[prefix+e.Name] = file{e.Hash, e.Mode}
	}
	return nil
}

// fileAt returns one file of a commit; ok is false if it is not there.
func (r *repo) fileAt(commit plumbing.Hash, name string) (f file, ok bool, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, err := r.git.CommitObject(commit)
	if err != nil {
		return file{}, false, fmt.Errorf("wiki commit %s: %w", commit, err)
	}
	t, err := c.Tree()
	if err != nil {
		return file{}, false, fmt.Errorf("wiki commit %s: %w", commit, err)
	}
	e, err := t.FindEntry(name)
	if errors.Is(err, object.ErrEntryNotFound) || errors.Is(err, object.ErrDirectoryNotFound) {
		return file{}, false, nil
	}
	if err != nil {
		return file{}, false, fmt.Errorf("wiki file %s in %s: %w", name, commit, err)
	}
	return file{e.Hash, e.Mode}, e.Mode.IsFile(), nil
}

func (r *repo) blob(h plumbing.Hash) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := r.git.BlobObject(h)
	if err != nil {
		return nil, fmt.Errorf("wiki object %s: %w", h, err)
	}
	rd, err := b.Reader()
	if err != nil {
		return nil, fmt.Errorf("wiki object %s: %w", h, err)
	}
	defer rd.Close()
	content, err := io.ReadAll(rd)
	if err != nil {
		return nil, fmt.Errorf("wiki object %s: %w", h, err)
	}
	return content, nil
}

func (r *repo) addBlob(content []byte) (file, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h, err := r.store(plumbing.BlobObject, content)
	return file{h, filemode.Regular}, err
}

// store writes an object and makes sure that it is on the disk. The caller holds the lock.
func (r *repo) store(kind plumbing.ObjectType, content []byte) (plumbing.Hash, error) {
	h := plumbing.ComputeHash(kind, content)
	if r.git.Storer.HasEncodedObject(h) == nil {
		return h, nil
	}
	o := r.git.Storer.NewEncodedObject()
	o.SetType(kind)
	o.SetSize(int64(len(content)))
	w, err := o.Writer()
	if err != nil {
		return h, err
	}
	if _, err := w.Write(content); err != nil {
		return h, err
	}
	if err := w.Close(); err != nil {
		return h, err
	}
	if _, err := r.git.Storer.SetEncodedObject(o); err != nil {
		return h, fmt.Errorf("write to the wiki repository: %w", err)
	}
	name := h.String()
	dir := filepath.Join(r.dir, "objects", name[:2])
	if err := errors.Join(syncPath(filepath.Join(dir, name[2:])), syncPath(dir), syncPath(filepath.Dir(dir))); err != nil {
		return h, fmt.Errorf("write to the wiki repository: %w", err)
	}
	return h, nil
}

func (r *repo) storeEncoded(e interface {
	Encode(plumbing.EncodedObject) error
}) (plumbing.Hash, error) {
	o := &plumbing.MemoryObject{}
	if err := e.Encode(o); err != nil {
		return plumbing.ZeroHash, err
	}
	rd, err := o.Reader()
	if err != nil {
		return plumbing.ZeroHash, err
	}
	content, err := io.ReadAll(rd)
	if err != nil {
		return plumbing.ZeroHash, err
	}
	return r.store(o.Type(), content)
}

// commit writes the snapshot as the successor of parent and moves the branch to it. Everything
// the commit needs is on the disk before the branch moves.
func (r *repo) commit(parent plumbing.Hash, files snapshot, message string, author Author) (plumbing.Hash, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	tree, err := r.writeTree(files, names, "")
	if err != nil {
		return plumbing.ZeroHash, err
	}
	now := time.Now()
	c := &object.Commit{
		Author:    object.Signature{Name: signatureText(author.Name, "?"), Email: signatureText(author.Email, ""), When: now},
		Committer: object.Signature{Name: systemAuthor.Name, Email: systemAuthor.Email, When: now},
		Message:   message,
		TreeHash:  tree,
	}
	if !parent.IsZero() {
		c.ParentHashes = []plumbing.Hash{parent}
	}
	h, err := r.storeEncoded(c)
	if err != nil {
		return h, err
	}
	return h, r.moveBranch(h)
}

// writeTree stores the folder prefix ("" or "a/b/") of the sorted names, all of which are in it.
func (r *repo) writeTree(files snapshot, names []string, prefix string) (plumbing.Hash, error) {
	t := &object.Tree{}
	for i := 0; i < len(names); {
		rest := names[i][len(prefix):]
		dir, _, isDir := strings.Cut(rest, "/")
		if !isDir {
			f := files[names[i]]
			t.Entries = append(t.Entries, object.TreeEntry{Name: rest, Mode: f.mode, Hash: f.hash})
			i++
			continue
		}
		sub := prefix + dir + "/"
		j := i
		for j < len(names) && strings.HasPrefix(names[j], sub) {
			j++
		}
		h, err := r.writeTree(files, names[i:j], sub)
		if err != nil {
			return h, err
		}
		t.Entries = append(t.Entries, object.TreeEntry{Name: dir, Mode: filemode.Dir, Hash: h})
		i = j
	}
	sort.Sort(object.TreeEntrySorter(t.Entries))
	return r.storeEncoded(t)
}

// moveBranch replaces the branch file the way git does it. go-git would truncate and rewrite
// the file in place, and a crash in between would lose the branch.
func (r *repo) moveBranch(h plumbing.Hash) error {
	name := filepath.Join(r.dir, filepath.FromSlash(r.branch.String()))
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(r.dir, ".branch-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, bytes.NewReader([]byte(h.String()+"\n")))
	if err = errors.Join(err, tmp.Chmod(0o644), tmp.Sync(), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), name); err != nil {
		return err
	}
	return syncPath(dir)
}

// syncPath flushes a file or directory to the disk.
func syncPath(name string) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

// signatureText keeps a name or address from breaking the commit's header.
func signatureText(s, def string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == '<' || r == '>' {
			return ' '
		}
		return r
	}, s))
	if s == "" {
		return def
	}
	return s
}

// dirOf is path.Dir with "" for the top.
func dirOf(name string) string {
	if d := path.Dir(name); d != "." {
		return d
	}
	return ""
}
