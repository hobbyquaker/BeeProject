package assistant

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/hobbyquaker/BeeProject/internal/llm"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// Attachments (item 97): files a person sends along with a message.
//
// They are uploaded first (internal/api/assistant_attachments.go), belong to nobody but that person,
// and to the conversation from the moment the message is sent. The model gets a picture, a PDF or a
// text in the provider's own form, once: like everything of a transcript it is there for every later
// question, read from the provider's cache. A session that begins anew from the texts (rollover.go)
// has their names only, and can look at one again with view_attachment; the files themselves are
// here for as long as the conversation is.
//
// To the model they are att1, att2 … in the order they were sent in the conversation.

var (
	// MaxAttachments of one message.
	MaxAttachments = 10
	// MaxAttached bounds the files a session carries, in bytes, those of one message included.
	// Every request sends all of them: 30 MB are 40 in the request, below the 50 MB OpenAI takes
	// and far below Anthropic's 128. A conversation that would carry more rolls over.
	MaxAttached int64 = 30 << 20
	// MaxAttachedCount bounds their number for the same reason: 100 pictures are what a model with
	// a smaller window takes.
	MaxAttachedCount = 80
)

// Files is where uploaded files are kept.
type Files interface {
	// Read answers a file by its stored name.
	Read(name string) ([]byte, error)
	// Remove deletes files; what cannot be deleted is left to the periodic clean-up.
	Remove(names []string)
}

// Attachment is an attached file as the store has it.
type Attachment = store.AssistantAttachment

// FileView is an attached file as the page sees it.
type FileView struct {
	ID string `json:"id"`
	// Name is what the assistant calls it: att1 ("" until its message is sent).
	Name        string `json:"name,omitempty"`
	Kind        string `json:"kind"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	// URL is the file as it was uploaded; ViewURL a picture as the model gets it, with its size.
	URL     string `json:"url"`
	ViewURL string `json:"view_url,omitempty"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	Pages   int    `json:"pages,omitempty"`
}

// ViewFile answers an attachment for the page.
func ViewFile(f Attachment) FileView {
	base := "/api/v1/assistant/attachments/" + f.ID
	v := FileView{ID: f.ID, Kind: f.Kind, Filename: f.Filename, ContentType: f.ContentType, Size: f.Size, URL: base + "/raw", Width: f.Width, Height: f.Height, Pages: f.Pages}
	if f.Number > 0 {
		v.Name = fileRef(f)
	}
	if f.Kind == llm.FileImage {
		v.ViewURL = base + "/view"
	}
	return v
}

func viewFiles(files []Attachment) []FileView {
	var out []FileView
	for _, f := range files {
		out = append(out, ViewFile(f))
	}
	return out
}

// attached is a file the session's record holds.
type attached struct {
	ID   string `json:"id"`
	Size int64  `json:"size"`
}

// FilesTaken answers the kinds of files a provider takes.
func FilesTaken(cfg llm.Config) []string { return llm.FileKinds(cfg.Kind, cfg.Pictures) }

// take gives the files of a message to the conversation.
func (a *Assistant) take(ctx context.Context, c *Conversation, ids []string, cfg llm.Config) ([]Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > MaxAttachments {
		return nil, &Error{CodeFilesMany, fmt.Sprintf("at most %d files with one message", MaxAttachments)}
	}
	gone := &Error{CodeFileGone, "an attached file is not there any more: attach it again"}
	kinds := FilesTaken(cfg)
	size := int64(0)
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return nil, &Error{CodeInvalid, "a file is attached twice"}
		}
		f, err := a.o.Store.AssistantAttachment(ctx, a.o.Store.DB(), c.UserID, id)
		if errors.Is(err, store.ErrNotFound) {
			return nil, gone
		}
		if err != nil {
			return nil, err
		}
		if !slices.Contains(kinds, f.Kind) {
			return nil, &Error{CodeFileType, "the model that is set up cannot read this kind of file"}
		}
		size += f.ModelSize
	}
	if size > MaxAttached {
		return nil, &Error{CodeFilesMany, fmt.Sprintf("the files are larger than %d MB together", MaxAttached>>20)}
	}
	files, err := a.o.Store.SendAssistantAttachments(ctx, c.UserID, c.ID, ids, NewFileID)
	if errors.Is(err, store.ErrNotFound) {
		return nil, gone
	}
	return files, err
}

// load is llm.Config.Load for a conversation: the content of its attachments, of no others.
func (a *Assistant) load(c *Conversation) func(id string) ([]byte, bool, error) {
	return func(id string) ([]byte, bool, error) {
		f, err := a.o.Store.AssistantAttachment(context.Background(), a.o.Store.DB(), c.UserID, id)
		if errors.Is(err, store.ErrNotFound) || (err == nil && f.ConversationID != c.ID) {
			return nil, false, nil
		}
		if err != nil {
			return nil, true, err
		}
		data, err := a.o.Files.Read(f.ModelName)
		return data, true, err
	}
}

// fileOf is an attachment as the provider layer takes it.
func fileOf(f Attachment) llm.File {
	return llm.File{ID: f.ID, Kind: f.Kind, Name: fileRef(f) + " " + f.Filename, MediaType: "image/jpeg"}
}

func fileRef(f Attachment) string { return fmt.Sprintf("att%d", f.Number) }

// describeFile is an attachment in one line, for the model.
func describeFile(f FileView) string {
	what := map[string]string{llm.FileImage: "picture", llm.FilePDF: "PDF", llm.FileText: "text file"}[f.Kind]
	switch {
	case f.Pages == 1:
		what += ", 1 page"
	case f.Pages > 1:
		what += fmt.Sprintf(", %d pages", f.Pages)
	}
	return fmt.Sprintf("%s %q (%s)", f.Name, oneLine(f.Filename, 120), what)
}

func describeFiles(files []FileView) string {
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = describeFile(f)
	}
	return strings.Join(names, ", ")
}

// hasLocked says whether the session's record holds a file. (c.mu held)
func (c *Conversation) hasLocked(id string) bool {
	return slices.ContainsFunc(c.attached, func(f attached) bool { return f.ID == id })
}

// roomLocked says whether the session's record has room for more files. (c.mu held)
func (c *Conversation) roomLocked(files []Attachment) bool {
	n, size := len(c.attached), int64(0)
	for _, f := range c.attached {
		size += f.Size
	}
	for _, f := range files {
		if !c.hasLocked(f.ID) {
			n++
			size += f.ModelSize
		}
	}
	return n <= MaxAttachedCount && size <= MaxAttached
}

// attach notes the files that go into the session's record now and answers them for the provider;
// those that are in it already are not sent twice.
func (c *Conversation) attach(files []Attachment) []llm.File {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []llm.File
	for _, f := range files {
		if c.hasLocked(f.ID) {
			continue
		}
		c.attached = append(c.attached, attached{f.ID, f.ModelSize})
		out = append(out, fileOf(f))
	}
	return out
}

// tell appends the person's message to the session, with its files.
func (t *turn) tell() {
	files := t.c.attach(t.files)
	if len(files) > 0 {
		t.sawData() // what stands in a file may be anybody's words
	}
	t.c.session.User(t.out.render(t.c.earlier()), files...)
}

// attachmentsOf are the conversation's attachments.
func (t *turn) attachmentsOf(ctx context.Context) ([]Attachment, error) {
	return t.a.o.Store.AssistantAttachments(ctx, t.a.o.Store.DB(), t.c.ID)
}

var attName = regexp.MustCompile(`^att([1-9][0-9]{0,5})$`)

// FindAttachment finds an attachment by the name the model knows it by; the error lists what there is.
func FindAttachment(all []Attachment, name string) (*Attachment, error) {
	if m := attName.FindStringSubmatch(strings.ToLower(strings.TrimSpace(name))); m != nil {
		n, _ := strconv.Atoi(m[1])
		for i := range all {
			if all[i].Number == n {
				return &all[i], nil
			}
		}
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("there is no attached file %q: the person has attached nothing in this conversation", name)
	}
	return nil, fmt.Errorf("there is no attached file %q; there is %s", name, describeFiles(viewFiles(all)))
}

// fileTools is the tool that shows an attachment again.
func fileTools() map[string]*tool {
	return toolMap(&tool{
		def: llm.Tool{Name: "view_attachment", Description: "Look again at a file the person attached earlier in this conversation (att1, att2 …). " +
			"Only needed when its content was set aside: a file attached to the message you are answering is in front of you already. Files attached to tasks cannot be opened, only named.",
			Schema: obj(map[string]any{"file": str("the file as the conversation names it: att1")}, "file")},
		words:    Words{"Sieht einen Anhang an", "Looks at an attachment"},
		describe: func(in map[string]any) string { return sArg(in, "file") },
		// one after the other: each has to know what the ones before brought along
		serial: true,
		run: func(ctx context.Context, t *turn, in map[string]any) (string, error) {
			_, text, err := t.view(ctx, in, false)
			return text, err
		},
		files: func(ctx context.Context, t *turn, in map[string]any) []llm.File {
			files, _, _ := t.view(ctx, in, true)
			return files
		},
	})
}

// view answers what view_attachment says, and with show the file itself.
func (t *turn) view(ctx context.Context, in map[string]any, show bool) ([]llm.File, string, error) {
	all, err := t.attachmentsOf(ctx)
	if err != nil {
		return nil, "", err
	}
	f, err := FindAttachment(all, sArg(in, "file"))
	if err != nil {
		return nil, "", refuse("%v", err)
	}
	if !slices.Contains(FilesTaken(t.cfg), f.Kind) {
		return nil, "", refuse("the model that is set up now cannot read %s", describeFile(ViewFile(*f)))
	}
	t.c.mu.Lock()
	has, room := t.c.hasLocked(f.ID), t.c.roomLocked([]Attachment{*f})
	t.c.mu.Unlock()
	switch {
	case has:
		return nil, describeFile(ViewFile(*f)) + " is in this conversation already, further up", nil
	case !room:
		return nil, "", refuse("the files opened so far are as much as fits: answer with what you have, and say what is still open")
	}
	if !show {
		return nil, describeFile(ViewFile(*f)), nil
	}
	return t.c.attach([]Attachment{*f}), "", nil
}

// fileNames titles a message without words.
func fileNames(files []Attachment) string {
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.Filename
	}
	return strings.Join(names, ", ")
}
