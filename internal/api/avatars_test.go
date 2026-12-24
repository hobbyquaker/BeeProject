package api

import (
	"bytes"
	"image/jpeg"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/hobbyquaker/BeeProject/internal/avatar"
	"github.com/hobbyquaker/BeeProject/internal/avatar/avatartest"
	"github.com/hobbyquaker/BeeProject/internal/store"
)

// putAvatar sends a multipart PUT /me/avatar with one part.
func (c *testClient) putAvatar(field string, content []byte) *testResponse {
	c.env.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile(field, `..\..\evil<script>.html`)
	if err != nil {
		c.env.t.Fatal(err)
	}
	part.Write(content)
	mw.Close()
	return c.request("PUT", "/me/avatar", &buf, map[string]string{"Content-Type": mw.FormDataContentType()})
}

func phonePhoto() []byte {
	return avatartest.PhoneJPEG(avatartest.Stored(avatartest.Quadrants(300, 400), 6), 6)
}

func TestAvatarUpload(t *testing.T) {
	env := newTestEnv(t)
	olga, pia := env.user("Olga"), env.user("Pia")
	olgaTap, piaTap := olga.listen(), pia.listen()

	var me store.User
	olga.putAvatar("file", phonePhoto()).ok(t, 200, &me)
	if me.ID != olga.ID || me.AvatarURL == nil || !strings.HasPrefix(*me.AvatarURL, store.AvatarURLPrefix) {
		t.Fatalf("user after the upload: %+v", me)
	}
	first := *me.AvatarURL

	// Everybody hears of it, with the user as every list shows it from now on.
	for _, tap := range []*eventTap{olgaTap, piaTap} {
		data := tap.expect(t, "user.updated")
		if u := data["user"].(map[string]any); u["avatar_url"] != first || u["id"] != float64(olga.ID) || data["actor_id"] != float64(olga.ID) {
			t.Errorf("user.updated: %v", data)
		}
	}
	var users []store.User
	pia.get("/users").ok(t, 200, &users)
	if users[0].AvatarURL == nil || *users[0].AvatarURL != first || users[1].AvatarURL != nil {
		t.Errorf("users: %+v", users)
	}
	olga.get("/me").ok(t, 200, &me)
	if me.AvatarURL == nil || *me.AvatarURL != first {
		t.Errorf("/me: %+v", me)
	}

	// Another signed-in user sees the picture: a JPEG of the server's making, cacheable for good.
	resp := pia.get(first).ok(t, 200, nil)
	h := resp.Header()
	if h.Get("Content-Type") != "image/jpeg" || h.Get("Cache-Control") != "private, max-age=31536000, immutable" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" || h.Get("ETag") == "" {
		t.Errorf("headers: %v", h)
	}
	img, err := jpeg.Decode(bytes.NewReader(resp.Body.Bytes()))
	if err != nil || img.Bounds().Dx() != avatar.Size || img.Bounds().Dy() != avatar.Size {
		t.Fatalf("served picture: %v, %v", err, img)
	}
	if bytes.Contains(resp.Body.Bytes(), []byte(avatartest.GPSMarker)) || bytes.Contains(resp.Body.Bytes(), []byte("Exif")) {
		t.Error("the served picture carries the metadata of the upload")
	}
	if r, g, b, _ := img.At(20, 20).RGBA(); r>>8 < 150 || g>>8 > 100 || b>>8 > 100 {
		t.Errorf("the top left corner is not red: the photo was not turned upright (%d %d %d)", r>>8, g>>8, b>>8)
	}
	if got := pia.request("GET", first, nil, map[string]string{"If-None-Match": h.Get("ETag")}); got.Code != 304 {
		t.Errorf("If-None-Match: %d", got.Code)
	}
	// Nobody else.
	env.anonymous().get(first).fail(t, 401, "unauthorized")

	// A new picture has a new address; the old one is gone.
	olga.putAvatar("file", phonePhoto()).ok(t, 200, &me)
	second := *me.AvatarURL
	if second == first {
		t.Fatal("the address did not change with the picture")
	}
	olgaTap.expect(t, "user.updated")
	piaTap.expect(t, "user.updated")
	pia.get(first).fail(t, 404, "not_found")
	pia.get(second).ok(t, 200, nil)

	// Removing it: back to initials, one event, and removing twice is fine and silent.
	olga.delete("/me/avatar").ok(t, 200, &me)
	if me.AvatarURL != nil {
		t.Errorf("after the removal: %+v", me)
	}
	if u := piaTap.expect(t, "user.updated")["user"].(map[string]any); u["avatar_url"] != nil {
		t.Errorf("user.updated after the removal: %v", u)
	}
	olgaTap.expect(t, "user.updated")
	pia.get(second).fail(t, 404, "not_found")
	olga.delete("/me/avatar").ok(t, 200, &me)
	piaTap.none(t)
}

func TestAvatarRefused(t *testing.T) {
	env := newTestEnv(t) // 1 MB upload limit
	olga := env.user("Olga")
	tap := olga.listen()

	for _, c := range []struct {
		name    string
		field   string
		content []byte
		status  int
		code    string
	}{
		{"no file", "other", phonePhoto(), 422, "validation"},
		{"empty", "file", nil, 422, "validation"},
		{"html", "file", []byte("<html><script>alert(1)</script></html>"), 422, "validation"},
		{"svg", "file", []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`), 422, "validation"},
		{"broken jpeg", "file", phonePhoto()[:200], 422, "validation"},
		{"too many bytes", "file", append(phonePhoto(), make([]byte, 1<<20)...), 413, "too_large"},
	} {
		if e := olga.putAvatar(c.field, c.content).fail(t, c.status, c.code); c.status == 422 && e.Fields["file"] == "" {
			t.Errorf("%s: no message for the field file", c.name)
		}
	}
	olga.request("PUT", "/me/avatar", `{"file": "x"}`, nil).fail(t, 400, "bad_request")
	env.anonymous().putAvatar("file", phonePhoto()).fail(t, 401, "unauthorized")
	env.anonymous().delete("/me/avatar").fail(t, 401, "unauthorized")
	olga.request("PUT", "/me/avatar", "x", map[string]string{"Origin": "https://evil.example"}).fail(t, 403, "forbidden")

	// Keys are 32 hex digits; anything else is simply not there.
	for _, key := range []string{"x", strings.Repeat("0", 32), strings.Repeat("g", 32), "..%2f..%2fbeeproject.db"} {
		olga.get(store.AvatarURLPrefix+key).fail(t, 404, "not_found")
	}

	var me store.User
	olga.get("/me").ok(t, 200, &me)
	if me.AvatarURL != nil {
		t.Errorf("a refused upload changed the user: %+v", me)
	}
	tap.none(t)
}

// D-25: a sign-in refreshes the picture of the identity provider, but an uploaded one stays;
// without it the provider's shows again.
func TestAvatarAndSignIn(t *testing.T) {
	env := newTestEnv(t)
	identity := store.Identity{Issuer: "https://idp.test", Subject: "olga", Name: "Olga", Email: "olga@example.test",
		AvatarURL: "https://idp.test/olga-1.png"}
	signIn := func() *store.User {
		t.Helper()
		u, err := env.store.UpsertUser(ctx(), env.db, identity)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	shown := func(u *store.User) string {
		if u.AvatarURL == nil {
			return ""
		}
		return *u.AvatarURL
	}

	u := signIn()
	if shown(u) != "https://idp.test/olga-1.png" {
		t.Fatalf("first sign-in: %q", shown(u))
	}
	token, err := env.store.CreateSession(ctx(), u.ID, 3600e9)
	if err != nil {
		t.Fatal(err)
	}
	olga := &testClient{env: env, ID: u.ID, Name: "Olga", token: token}

	var me store.User
	olga.putAvatar("file", phonePhoto()).ok(t, 200, &me)
	uploaded := shown(&me)

	identity.AvatarURL = "https://idp.test/olga-2.png"
	if got := shown(signIn()); got != uploaded {
		t.Errorf("a sign-in replaced the uploaded picture with %q", got)
	}
	olga.delete("/me/avatar").ok(t, 200, &me)
	if got := shown(&me); got != "https://idp.test/olga-2.png" {
		t.Errorf("after the removal %q, want the picture of the last sign-in", got)
	}
	identity.AvatarURL = "https://idp.test/olga-3.png"
	if got := shown(signIn()); got != "https://idp.test/olga-3.png" {
		t.Errorf("sign-in without an upload: %q", got)
	}
	identity.AvatarURL = ""
	if got := shown(signIn()); got != "" {
		t.Errorf("sign-in without a picture: %q", got)
	}

	// The picture goes with the user.
	olga.putAvatar("file", phonePhoto()).ok(t, 200, &me)
	if _, err := env.db.Exec(`DELETE FROM sessions; DELETE FROM users WHERE id = ?`, u.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := env.db.QueryRow(`SELECT count(*) FROM user_avatars`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d pictures left after deleting the user, %v", n, err)
	}
}
