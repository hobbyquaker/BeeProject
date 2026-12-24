package config

import (
	"strings"
	"testing"
	"time"
)

func TestFromEnv(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
		check   func(t *testing.T, c *Config)
	}{
		{name: "nothing set", env: nil, wantErr: "no way to sign in"},
		{name: "admins", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_ADMINS": " Olga@Example.org , jonas@example.org,,olga@example.org "}, check: func(t *testing.T, c *Config) {
			if len(c.Admins) != 2 || !c.IsAdmin("olga@example.org") || !c.IsAdmin(" OLGA@example.ORG") || !c.IsAdmin("jonas@example.org") || c.IsAdmin("pia@example.org") || c.IsAdmin("") {
				t.Errorf("admins: %v", c.Admins)
			}
		}},
		{name: "no admins", env: map[string]string{"BEE_DEV_AUTH": "true"}, check: func(t *testing.T, c *Config) {
			if len(c.Admins) != 0 || c.IsAdmin("") || c.IsAdmin("olga@example.org") || c.FakeLLM {
				t.Errorf("admins: %v", c.Admins)
			}
		}},
		{name: "admins not addresses", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_ADMINS": "olga"}, wantErr: "BEE_ADMINS"},
		{name: "admins with a name", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_ADMINS": "Olga <olga@example.org>"}, wantErr: "BEE_ADMINS"},
		{name: "fake model without dev auth", env: map[string]string{"BEE_OIDC_ISSUER": "https://id.example/", "BEE_OIDC_CLIENT_ID": "bee", "BEE_DEV_FAKE_LLM": "true"}, wantErr: "BEE_DEV_FAKE_LLM"},
		{name: "fake model", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_DEV_FAKE_LLM": "true", "BEE_DEFAULT_TIMEZONE": "Europe/Berlin"}, check: func(t *testing.T, c *Config) {
			if !c.FakeLLM || c.AssistantLocation().String() != "Europe/Berlin" {
				t.Errorf("fake %v, location %v", c.FakeLLM, c.AssistantLocation())
			}
		}},
		{name: "dev auth defaults", env: map[string]string{"BEE_DEV_AUTH": "true"}, check: func(t *testing.T, c *Config) {
			if c.Listen != ":8080" || c.MaxUploadMB != 25 || c.BaseURL != "http://localhost:8080" || c.OIDCEnabled() || c.SecureCookies() || c.SourceURL != "" {
				t.Errorf("unexpected defaults: %+v", c)
			}
			if c.DBPath() != "data/beeproject.db" || c.UploadDir() != "data/uploads" {
				t.Errorf("paths: %s %s", c.DBPath(), c.UploadDir())
			}
		}},
		{name: "oidc", env: map[string]string{
			"BEE_OIDC_ISSUER": "https://id.example/o/bee/", "BEE_OIDC_CLIENT_ID": "bee",
			"BEE_BASE_URL": "https://bee.example/", "BEE_MAX_UPLOAD_MB": "5",
		}, check: func(t *testing.T, c *Config) {
			if !c.OIDCEnabled() || !c.SecureCookies() || c.BaseURL != "https://bee.example" || c.MaxUploadBytes() != 5<<20 {
				t.Errorf("unexpected: %+v", c)
			}
			if len(c.OIDCScopes) != 3 {
				t.Errorf("scopes: %v", c.OIDCScopes)
			}
		}},
		{name: "issuer without client", env: map[string]string{"BEE_OIDC_ISSUER": "https://id.example"}, wantErr: "must be set together"},
		{name: "bad bool", env: map[string]string{"BEE_DEV_AUTH": "yes please"}, wantErr: "BEE_DEV_AUTH"},
		{name: "bad upload", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_MAX_UPLOAD_MB": "0"}, wantErr: "BEE_MAX_UPLOAD_MB"},
		{name: "wiki remote on disk", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_WIKI_REMOTE_URL": "/srv/wiki.git"}, wantErr: "BEE_WIKI_REMOTE_URL"},
		{name: "wiki remote as a file", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_WIKI_REMOTE_URL": "file:///srv/wiki.git"}, wantErr: "BEE_WIKI_REMOTE_URL"},
		{name: "wiki remote over ssh without a key", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_WIKI_REMOTE_URL": "git@git.example:bee/wiki.git"}, wantErr: "BEE_WIKI_REMOTE_SSH_KEY"},
		{name: "source url", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_SOURCE_URL": "https://git.example/bee"}, check: func(t *testing.T, c *Config) {
			if c.SourceURL != "https://git.example/bee" {
				t.Errorf("source url: %q", c.SourceURL)
			}
		}},
		{name: "source url as a script", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_SOURCE_URL": "javascript:alert(1)"}, wantErr: "BEE_SOURCE_URL"},
		{name: "mail defaults", env: map[string]string{"BEE_DEV_AUTH": "true"}, check: func(t *testing.T, c *Config) {
			if c.MailEnabled() || c.SMTPPort != 25 || c.DefaultLocale != "en" || c.DefaultTimezone != "UTC" ||
				c.MailTick != 30*time.Second || c.MailDelayUnit != time.Minute {
				t.Errorf("unexpected: %+v", c)
			}
		}},
		{name: "mail", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_SMTP_HOST": "relay.example", "BEE_SMTP_FROM": "BeeProject <bee@example.org>",
			"BEE_SMTP_TLS": "TLS", "BEE_SMTP_USERNAME": "bee", "BEE_SMTP_PASSWORD": " s3cret ", "BEE_DEFAULT_LOCALE": "de",
			"BEE_DEFAULT_TIMEZONE": "Europe/Berlin"}, check: func(t *testing.T, c *Config) {
			if !c.MailEnabled() || c.SMTPPort != 465 || c.SMTPTLS != "tls" || c.SMTPPassword != " s3cret " || c.DefaultLocale != "de" {
				t.Errorf("unexpected: %+v", c)
			}
		}},
		{name: "mail without sender", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_SMTP_HOST": "relay.example"}, wantErr: "BEE_SMTP_FROM"},
		{name: "mail host with port", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_SMTP_HOST": "relay.example:25", "BEE_SMTP_FROM": "bee@example.org"}, wantErr: "BEE_SMTP_HOST"},
		{name: "mail tls mode", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_SMTP_TLS": "ssl"}, wantErr: "BEE_SMTP_TLS"},
		{name: "mail password in the clear", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_SMTP_HOST": "relay.example", "BEE_SMTP_FROM": "bee@example.org",
			"BEE_SMTP_USERNAME": "bee", "BEE_SMTP_PASSWORD": "x", "BEE_SMTP_TLS": "none"}, wantErr: "encrypted"},
		{name: "mail password without user", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_SMTP_HOST": "relay.example", "BEE_SMTP_FROM": "bee@example.org",
			"BEE_SMTP_PASSWORD": "x"}, wantErr: "BEE_SMTP_USERNAME"},
		{name: "default locale", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_DEFAULT_LOCALE": "fr"}, wantErr: "BEE_DEFAULT_LOCALE"},
		{name: "default timezone", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_DEFAULT_TIMEZONE": "Berlin"}, wantErr: "BEE_DEFAULT_TIMEZONE"},
		{name: "base url with path", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_BASE_URL": "https://x.example/bee"}, wantErr: "must not have a path"},
		{name: "base url scheme", env: map[string]string{"BEE_DEV_AUTH": "true", "BEE_BASE_URL": "bee.example"}, wantErr: "BEE_BASE_URL"},
		{name: "scopes without openid", env: map[string]string{
			"BEE_OIDC_ISSUER": "https://id.example", "BEE_OIDC_CLIENT_ID": "bee", "BEE_OIDC_SCOPES": "profile",
		}, wantErr: "openid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := FromEnv(func(k string) string { return tt.env[k] })
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, c)
		})
	}
}
