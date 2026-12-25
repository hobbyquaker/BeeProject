package push_test

import (
	"testing"
	"time"

	"github.com/hobbyquaker/BeeProject/internal/push"
	"github.com/hobbyquaker/BeeProject/internal/push/pushtest"
)

func TestAuthorization(t *testing.T) {
	key, err := push.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	id, err := push.NewIdentity(key, "https://bee.example.org")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	header, err := id.Authorization("https://web.push.apple.com", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := pushtest.CheckAuthorization(header, "https://web.push.apple.com", now); err != nil {
		t.Error(err)
	}
	if pushtest.CheckAuthorization(header, "https://fcm.googleapis.com", now) == nil {
		t.Error("good for another push service")
	}
	again, err := push.NewIdentity(key, "https://bee.example.org")
	if err != nil || again.PublicKey() != id.PublicKey() || len(id.PublicKey()) != 87 {
		t.Errorf("public key %q, then %q, %v", id.PublicKey(), again.PublicKey(), err)
	}
	if _, err := push.NewIdentity(key[:31], ""); err == nil {
		t.Error("took a damaged key")
	}
}
