// Package config reads the configuration from the environment (see docs/api.md, Configuration).
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // time zones also where the system has none (a minimal container image)
)

// Config is the validated configuration of one instance.
type Config struct {
	// Version is the running build's; the program sets it, not the environment.
	Version string

	Listen  string
	DataDir string
	// BaseURL is the public URL without a trailing slash.
	BaseURL string

	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCScopes       []string

	DevAuth     bool
	MaxUploadMB int

	// Admins are the e-mail addresses of the instance's admins (BEE_ADMINS), lower case. An admin
	// sets up the assistant and sees the administration page; nothing else depends on the role. Without any, nobody can.
	Admins []string
	// FakeLLM mounts a scripted language model at /dev/fake-llm/ for end-to-end tests of the
	// assistant (BEE_DEV_FAKE_LLM; only with BEE_DEV_AUTH).
	FakeLLM bool
	// DevPushOrigin is the origin of a push service of a test (BEE_DEV_PUSH_ORIGIN; only with
	// BEE_DEV_AUTH). It may be on this machine, which no real one may.
	DevPushOrigin string

	// The git remote the wiki is mirrored to, empty for none, and the credentials for it.
	WikiRemoteURL    string
	WikiRemoteToken  string
	WikiRemoteSSHKey string // path of a private key

	// SourceURL is where the source of the running version can be had (AGPL section 13), empty to
	// show no link.
	SourceURL string

	// Mail (docs/api.md, Watching, e-mail and the summary). Without SMTPHost nothing is sent.
	SMTPHost     string
	SMTPPort     int
	SMTPFrom     string // an address, with or without a display name
	SMTPUsername string
	SMTPPassword string
	// SMTPTLS: "" (STARTTLS if the server offers it), "none", "starttls" (required) or "tls"
	// (TLS from the first byte).
	SMTPTLS string

	// Language and time zone of e-mails to users who have not chosen any.
	DefaultLocale   string
	DefaultTimezone string

	// For tests of the mail queue with the real binary: how often the queue is looked at, and how
	// long a "minute" of a user's collection period lasts.
	MailTick      time.Duration
	MailDelayUnit time.Duration
}

// Load reads the configuration from the process environment.
func Load() (*Config, error) { return FromEnv(os.Getenv) }

// FromEnv builds the configuration from a lookup function, so tests need no real environment.
func FromEnv(getenv func(string) string) (*Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	c := &Config{
		Listen:           get("BEE_LISTEN", ":8080"),
		DataDir:          get("BEE_DATA_DIR", "./data"),
		BaseURL:          strings.TrimRight(get("BEE_BASE_URL", "http://localhost:8080"), "/"),
		OIDCIssuer:       get("BEE_OIDC_ISSUER", ""),
		OIDCClientID:     get("BEE_OIDC_CLIENT_ID", ""),
		OIDCClientSecret: get("BEE_OIDC_CLIENT_SECRET", ""),
		OIDCScopes:       strings.Fields(get("BEE_OIDC_SCOPES", "openid profile email")),

		WikiRemoteURL:    get("BEE_WIKI_REMOTE_URL", ""),
		WikiRemoteToken:  get("BEE_WIKI_REMOTE_TOKEN", ""),
		WikiRemoteSSHKey: get("BEE_WIKI_REMOTE_SSH_KEY", ""),

		SourceURL:     get("BEE_SOURCE_URL", ""),
		DevPushOrigin: get("BEE_DEV_PUSH_ORIGIN", ""),

		SMTPHost:     get("BEE_SMTP_HOST", ""),
		SMTPFrom:     get("BEE_SMTP_FROM", ""),
		SMTPUsername: get("BEE_SMTP_USERNAME", ""),
		SMTPPassword: getenv("BEE_SMTP_PASSWORD"), // as it is: a password may begin or end with a blank
		SMTPTLS:      strings.ToLower(get("BEE_SMTP_TLS", "")),

		DefaultLocale:   get("BEE_DEFAULT_LOCALE", "en"),
		DefaultTimezone: get("BEE_DEFAULT_TIMEZONE", "UTC"),
	}

	var errs []error
	var err error
	if c.DevAuth, err = strconv.ParseBool(get("BEE_DEV_AUTH", "false")); err != nil {
		errs = append(errs, errors.New("BEE_DEV_AUTH must be true or false"))
	}
	if c.FakeLLM, err = strconv.ParseBool(get("BEE_DEV_FAKE_LLM", "false")); err != nil {
		errs = append(errs, errors.New("BEE_DEV_FAKE_LLM must be true or false"))
	} else if c.FakeLLM && !c.DevAuth {
		errs = append(errs, errors.New("BEE_DEV_FAKE_LLM is for tests: it needs BEE_DEV_AUTH=true"))
	}
	if c.DevPushOrigin != "" && !c.DevAuth {
		errs = append(errs, errors.New("BEE_DEV_PUSH_ORIGIN is for tests: it needs BEE_DEV_AUTH=true"))
	}
	for _, a := range strings.Split(get("BEE_ADMINS", ""), ",") {
		a = strings.ToLower(strings.TrimSpace(a))
		if a == "" {
			continue
		}
		if addr, err := mail.ParseAddress(a); err != nil || addr.Address != a {
			errs = append(errs, fmt.Errorf("BEE_ADMINS must be e-mail addresses separated by commas (%q is none)", a))
			continue
		}
		if !contains(c.Admins, a) {
			c.Admins = append(c.Admins, a)
		}
	}
	if c.MaxUploadMB, err = strconv.Atoi(get("BEE_MAX_UPLOAD_MB", "25")); err != nil || c.MaxUploadMB < 1 {
		errs = append(errs, errors.New("BEE_MAX_UPLOAD_MB must be a positive number"))
	}
	if u, err := url.Parse(c.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, errors.New("BEE_BASE_URL must be an http or https URL"))
	} else if u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		errs = append(errs, errors.New("BEE_BASE_URL must not have a path (BeeProject is served from the root)"))
	}
	if (c.OIDCIssuer == "") != (c.OIDCClientID == "") {
		errs = append(errs, errors.New("BEE_OIDC_ISSUER and BEE_OIDC_CLIENT_ID must be set together"))
	}
	if !c.OIDCEnabled() && !c.DevAuth {
		errs = append(errs, errors.New("no way to sign in: set BEE_OIDC_ISSUER and BEE_OIDC_CLIENT_ID (or BEE_DEV_AUTH=true for local development)"))
	}
	if c.OIDCEnabled() && !contains(c.OIDCScopes, "openid") {
		errs = append(errs, errors.New("BEE_OIDC_SCOPES must contain openid"))
	}
	if c.WikiRemoteURL != "" {
		if err := checkWikiRemote(c.WikiRemoteURL, c.WikiRemoteSSHKey); err != nil {
			errs = append(errs, err)
		}
	}
	if c.SourceURL != "" {
		if u, err := url.Parse(c.SourceURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("BEE_SOURCE_URL must be an http or https URL"))
		}
	}
	errs = append(errs, c.loadMail(get)...)
	if len(errs) > 0 {
		return nil, fmt.Errorf("configuration: %w", errors.Join(errs...))
	}
	return c, nil
}

// loadMail reads and checks the settings for e-mail.
func (c *Config) loadMail(get func(key, def string) string) (errs []error) {
	switch c.SMTPTLS {
	case "", "none", "starttls", "tls":
	default:
		errs = append(errs, errors.New("BEE_SMTP_TLS must be none, starttls or tls"))
	}
	defPort := "25"
	if c.SMTPTLS == "tls" {
		defPort = "465"
	}
	var err error
	if c.SMTPPort, err = strconv.Atoi(get("BEE_SMTP_PORT", defPort)); err != nil || c.SMTPPort < 1 || c.SMTPPort > 65535 {
		errs = append(errs, errors.New("BEE_SMTP_PORT must be a port number"))
	}
	if c.SMTPHost != "" {
		if strings.ContainsAny(c.SMTPHost, "/: \t") {
			errs = append(errs, errors.New("BEE_SMTP_HOST must be a host name without scheme or port (the port is BEE_SMTP_PORT)"))
		}
		if addr, err := mail.ParseAddress(c.SMTPFrom); err != nil {
			errs = append(errs, errors.New("BEE_SMTP_FROM must be set to the sender's address when BEE_SMTP_HOST is set (bee@example.org or BeeProject <bee@example.org>)"))
		} else if strings.ContainsAny(addr.Address+addr.Name, "\r\n") {
			errs = append(errs, errors.New("BEE_SMTP_FROM must be one line"))
		}
		if c.SMTPPassword != "" && c.SMTPUsername == "" {
			errs = append(errs, errors.New("BEE_SMTP_USERNAME must be set when BEE_SMTP_PASSWORD is"))
		}
		if c.SMTPUsername != "" && c.SMTPTLS == "none" {
			errs = append(errs, errors.New("BEE_SMTP_USERNAME needs an encrypted connection: BEE_SMTP_TLS must not be none"))
		}
	}
	if c.DefaultLocale != "de" && c.DefaultLocale != "en" {
		errs = append(errs, errors.New("BEE_DEFAULT_LOCALE must be de or en"))
	}
	if _, err := time.LoadLocation(c.DefaultTimezone); err != nil || c.DefaultTimezone == "Local" {
		errs = append(errs, errors.New("BEE_DEFAULT_TIMEZONE must be a time zone name such as Europe/Berlin"))
	}
	if c.MailTick, err = time.ParseDuration(get("BEE_MAIL_TICK", "30s")); err != nil || c.MailTick < 100*time.Millisecond {
		errs = append(errs, errors.New("BEE_MAIL_TICK must be a duration of at least 100ms"))
	}
	if c.MailDelayUnit, err = time.ParseDuration(get("BEE_MAIL_DELAY_UNIT", "1m")); err != nil || c.MailDelayUnit <= 0 {
		errs = append(errs, errors.New("BEE_MAIL_DELAY_UNIT must be a duration"))
	}
	return errs
}

// IsAdmin reports whether the account with this e-mail address is an admin of the instance. The
// comparison ignores case; an empty address is nobody.
func (c *Config) IsAdmin(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	return email != "" && contains(c.Admins, email)
}

// AssistantLocation is the time zone the assistant's day (its daily limit) ends in: the
// instance's default time zone.
func (c *Config) AssistantLocation() *time.Location {
	if loc, err := time.LoadLocation(c.DefaultTimezone); err == nil && c.DefaultTimezone != "" {
		return loc
	}
	return time.UTC
}

// MailEnabled reports whether a mail server is configured.
func (c *Config) MailEnabled() bool { return c.SMTPHost != "" }

// OIDCEnabled reports whether sign-in through OIDC is configured.
func (c *Config) OIDCEnabled() bool { return c.OIDCIssuer != "" && c.OIDCClientID != "" }

// SecureCookies reports whether cookies get the Secure attribute (public URL is https).
func (c *Config) SecureCookies() bool { return strings.HasPrefix(c.BaseURL, "https://") }

// DBPath is the SQLite database file.
func (c *Config) DBPath() string { return filepath.Join(c.DataDir, "beeproject.db") }

// UploadDir holds the uploaded files.
func (c *Config) UploadDir() string { return filepath.Join(c.DataDir, "uploads") }

// WikiDir is the git repository of the wiki.
func (c *Config) WikiDir() string { return filepath.Join(c.DataDir, "wiki") }

// WikiKnownHosts is the file with the ssh host keys of the wiki's remote.
func (c *Config) WikiKnownHosts() string { return filepath.Join(c.DataDir, "wiki_known_hosts") }

// MaxUploadBytes is the size limit per uploaded file.
func (c *Config) MaxUploadBytes() int64 { return int64(c.MaxUploadMB) << 20 }

// checkWikiRemote accepts https://host/path, ssh://git@host/path and git@host:path. Other kinds
// of address would need a git executable.
func checkWikiRemote(raw, sshKey string) error {
	isSSH := false
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "ssh") {
			return errors.New("BEE_WIKI_REMOTE_URL must be an https or ssh address")
		}
		isSSH = u.Scheme == "ssh"
	} else {
		host, path, ok := strings.Cut(raw, ":")
		if !ok || host == "" || path == "" || strings.Contains(host, "/") {
			return errors.New("BEE_WIKI_REMOTE_URL must be an https or ssh address")
		}
		isSSH = true
	}
	if isSSH && sshKey == "" {
		return errors.New("BEE_WIKI_REMOTE_SSH_KEY must be set for an ssh BEE_WIKI_REMOTE_URL")
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
