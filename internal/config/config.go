// Package config loads and saves PSATUI's config.yaml and stores the member's
// private API key in the OS keyring. The private key is never written to disk.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
	"go.yaml.in/yaml/v3"

	"github.com/byitkc/psatui/internal/paths"
)

// keyringService is the OS keyring service name for PSATUI secrets.
const keyringService = "psatui"

var (
	// ErrNotFound means config.yaml does not exist yet (first run).
	ErrNotFound = errors.New("config not found")
	// ErrNoPrivateKey means the keyring has no private key for this config.
	ErrNoPrivateKey = errors.New("private key not found in keyring")
)

// Config is the on-disk configuration. It holds nothing secret.
type Config struct {
	// Site is the PSA host, e.g. "na.myconnectwise.net".
	Site string `yaml:"site"`
	// CompanyID is the PSA company identifier used at login.
	CompanyID string `yaml:"company_id"`
	// PublicKey is the member API public key.
	PublicKey string `yaml:"public_key"`
	// ClientID is the ConnectWise developer clientId sent with every request.
	ClientID string `yaml:"client_id"`
}

// Validate normalizes Site to a bare host and checks that every field is set.
func (c *Config) Validate() error {
	c.Site = normalizeSite(c.Site)
	c.CompanyID = strings.TrimSpace(c.CompanyID)
	c.PublicKey = strings.TrimSpace(c.PublicKey)
	c.ClientID = strings.TrimSpace(c.ClientID)

	var missing []string
	for _, f := range []struct{ name, value string }{
		{"site", c.Site},
		{"company_id", c.CompanyID},
		{"public_key", c.PublicKey},
		{"client_id", c.ClientID},
	} {
		if f.value == "" {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing config fields: %s", strings.Join(missing, ", "))
	}
	if strings.ContainsAny(c.Site, "/?# ") {
		return fmt.Errorf("site %q must be a host name, e.g. na.myconnectwise.net", c.Site)
	}
	return nil
}

// normalizeSite accepts "na.myconnectwise.net", "https://na.myconnectwise.net/",
// or a URL with a path, and returns the bare host.
func normalizeSite(site string) string {
	site = strings.TrimSpace(site)
	if strings.Contains(site, "://") {
		if u, err := url.Parse(site); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return strings.TrimRight(site, "/")
}

// keyringUser is the keyring account name: the same companyId+publicKey string
// PSA uses as the Basic auth username, so different key pairs never collide.
func (c Config) keyringUser() string {
	return c.CompanyID + "+" + c.PublicKey
}

// Path returns the config.yaml location.
func Path() (string, error) {
	return paths.ConfigFile()
}

// Load reads and validates the config at path. It returns ErrNotFound when the
// file does not exist.
func Load(path string) (Config, error) {
	var c Config
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := c.Validate(); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Save validates c and writes it to path atomically with 0600 permissions.
func Save(path string, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	return paths.WriteFile(path, data)
}

// PrivateKey returns the private key stored in the OS keyring for c.
func (c Config) PrivateKey() (string, error) {
	key, err := keyring.Get(keyringService, c.keyringUser())
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNoPrivateKey
	}
	if err != nil {
		return "", fmt.Errorf("read private key from keyring: %w", err)
	}
	return key, nil
}

// SetPrivateKey stores key in the OS keyring for c.
func (c Config) SetPrivateKey(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("private key is empty")
	}
	if err := keyring.Set(keyringService, c.keyringUser(), key); err != nil {
		return fmt.Errorf("save private key to keyring: %w", err)
	}
	return nil
}

// DeletePrivateKey removes c's private key from the OS keyring. A missing key
// is not an error.
func (c Config) DeletePrivateKey() error {
	err := keyring.Delete(keyringService, c.keyringUser())
	if err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("delete private key from keyring: %w", err)
	}
	return nil
}
