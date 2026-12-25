package api

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/db/dbtest"
	"github.com/hobbyquaker/BeeProject/internal/fakellm"
)

func TestInstance(t *testing.T) {
	env, olga, jonas, _ := assistantEnv(t, fakellm.Script{})
	env.anonymous().get("/instance").fail(t, 401, "unauthorized")
	jonas.get("/instance").fail(t, 403, "forbidden")

	env.cfg.Version = "1.2.3"
	env.cfg.OIDCIssuer, env.cfg.OIDCClientID, env.cfg.OIDCClientSecret = "https://id.example.org/app/bee/", "bee", "hush-oidc"
	env.cfg.SMTPHost, env.cfg.SMTPPort, env.cfg.SMTPFrom = "mail.example.org", 587, "Bee <bee@example.org>"
	env.cfg.SMTPUsername, env.cfg.SMTPPassword = "hush-user", "hush-smtp"
	env.cfg.WikiRemoteURL, env.cfg.WikiRemoteToken = "https://hush-git@git.example.org/wiki.git", "hush-token"
	dbtest.Project(t, env.db, "BEE", jonas.ID) // counted, though Olga is not in it

	var got instanceBody
	res := olga.get("/instance")
	res.ok(t, 200, &got)
	if got.Version != "1.2.3" || got.SignIn != "id.example.org" || got.Users != 2 || got.Projects != 1 || !got.WikiMirror ||
		!slices.Equal(got.Admins, []string{"olga@example.test"}) {
		t.Errorf("%+v", got)
	}
	if got.Mail.Server != "mail.example.org:587" || got.Mail.From != "Bee <bee@example.org>" || got.Mail.Waiting != 0 || got.Mail.LastSentAt != nil {
		t.Errorf("mail: %+v", got.Mail)
	}
	if strings.Contains(res.Body.String(), "hush") {
		t.Errorf("a secret: %s", res.Body.String())
	}

	// Two given up, one of them before the last success; one still waiting.
	mail := func(period, state, created string, sent, reason any) {
		dbtest.Exec(t, env.db, `INSERT INTO mail_outbox (user_id, kind, period, state, created_at, sent_at, last_error) VALUES (?, 'bundle', ?, ?, ?, ?, ?)`,
			jonas.ID, period, state, created, sent, reason)
	}
	mail("n1", "failed", "2026-12-01T10:00:00.000Z", nil, "old")
	mail("n2", "sent", "2026-12-02T10:00:00.000Z", "2026-12-02T10:01:00.000Z", nil)
	got = instanceBody{}
	olga.get("/instance").ok(t, 200, &got)
	if m := got.Mail; m.Failed != 0 || m.LastError != nil || m.LastSentAt == nil {
		t.Errorf("after a success: %+v", m.MailQueue)
	}
	mail("n3", "failed", "2026-12-03T10:00:00.000Z", nil, "refused")
	mail("n4", "queued", "2026-12-04T10:00:00.000Z", nil, "no route")
	olga.get("/instance").ok(t, 200, &got)
	if m := got.Mail; m.Waiting != 1 || m.Failed != 1 || m.LastError == nil || *m.LastError != "no route" {
		t.Errorf("queue: %+v", m.MailQueue)
	}
}

// The palette is drawn by the interface (web/src/lib/utils/projectColor.ts); the server accepts the same keys.
func TestPaletteIsTheInterfaces(t *testing.T) {
	src, err := os.ReadFile("../../web/src/lib/utils/projectColor.ts")
	if err != nil {
		t.Skip("no frontend here")
	}
	list := regexp.MustCompile(`(?s)PROJECT_COLORS = \[(.*?)\]`).FindSubmatch(src)
	if list == nil {
		t.Fatal("PROJECT_COLORS not found")
	}
	var keys []string
	for _, m := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(list[1], -1) {
		keys = append(keys, string(m[1]))
	}
	if !slices.Equal(keys, projectColors) {
		t.Errorf("interface %v, server %v", keys, projectColors)
	}
}
