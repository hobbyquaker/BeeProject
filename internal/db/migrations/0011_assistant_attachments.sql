-- What a person attached to their messages to the assistant (item 97): pictures, PDFs, text files. Only a
-- new table: nothing that exists changes.
--
-- An attachment belongs to one user and is nobody else's to see. Until its message is sent it belongs to
-- no conversation (such rows go after a day); then it goes with the conversation. `number` names it within
-- the conversation (att1, att2 …). `stored_name` is the file as it was uploaded, `model_name` what the model
-- gets of it: a picture scaled down and without its metadata, a text as UTF-8; the same file where nothing
-- had to be done. Both are names in the upload directory. A conversation that continues another one has rows
-- of its own that name the same files, so a file goes with the last row that names it.
CREATE TABLE assistant_attachments (
    id              TEXT PRIMARY KEY,
    user_id         INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conversation_id TEXT REFERENCES assistant_conversations(id) ON DELETE CASCADE,
    number          INTEGER NOT NULL DEFAULT 0,
    kind            TEXT NOT NULL CHECK (kind IN ('image', 'pdf', 'text')),
    filename        TEXT NOT NULL,
    content_type    TEXT NOT NULL,
    size            INTEGER NOT NULL,
    stored_name     TEXT NOT NULL,
    model_name      TEXT NOT NULL,
    model_size      INTEGER NOT NULL,
    width           INTEGER NOT NULL DEFAULT 0, -- of the picture the model gets
    height          INTEGER NOT NULL DEFAULT 0,
    pages           INTEGER NOT NULL DEFAULT 0, -- of a PDF; 0: not known
    created_at      TEXT NOT NULL,
    CHECK ((conversation_id IS NULL) = (number = 0))
) WITHOUT ROWID;
CREATE UNIQUE INDEX assistant_attachments_conversation ON assistant_attachments(conversation_id, number) WHERE conversation_id IS NOT NULL;
CREATE INDEX assistant_attachments_user ON assistant_attachments(user_id);
CREATE INDEX assistant_attachments_stored ON assistant_attachments(stored_name);
CREATE INDEX assistant_attachments_model ON assistant_attachments(model_name);
