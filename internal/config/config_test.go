package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

func validConfig() Config {
	return Config{
		Site:      "na.myconnectwise.net",
		CompanyID: "examplecorp",
		PublicKey: "pubkey123",
		ClientID:  "00000000-0000-0000-0000-000000000000",
	}
}

func TestLoadMissingIsErrNotFound(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "config.yaml"))
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "psatui", "config.yaml")
	want := validConfig()

	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("Load = %+v, want %+v", got, want)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("perm = %o, want 600", perm)
		}
	}
}

func TestSaveRejectsInvalidAndWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	c := validConfig()
	c.ClientID = ""

	if err := Save(path, c); err == nil {
		t.Fatal("Save accepted config without client_id")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("config file written despite invalid config: %v", err)
	}
}

func TestLoadReportsBadFiles(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{"invalid yaml", "site: [unclosed", "parse"},
		{"missing fields", "site: na.myconnectwise.net\n", "company_id, public_key, client_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidateNormalizesSite(t *testing.T) {
	tests := []struct {
		in, want string
		wantErr  bool
	}{
		{in: "na.myconnectwise.net", want: "na.myconnectwise.net"},
		{in: "  na.myconnectwise.net/ ", want: "na.myconnectwise.net"},
		{in: "https://na.myconnectwise.net/", want: "na.myconnectwise.net"},
		{in: "https://na.myconnectwise.net/v4_6_release/apis/3.0", want: "na.myconnectwise.net"},
		{in: "psa.example.com:8443", want: "psa.example.com:8443"},
		{in: "na.myconnectwise.net/v4_6_release", wantErr: true},
		{in: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			c := validConfig()
			c.Site = tt.in
			err := c.Validate()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Validate accepted site %q (normalized %q)", tt.in, c.Site)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.Site != tt.want {
				t.Errorf("Site = %q, want %q", c.Site, tt.want)
			}
		})
	}
}

func TestPrivateKeyKeyring(t *testing.T) {
	keyring.MockInit()
	c := validConfig()

	if _, err := c.PrivateKey(); !errors.Is(err, ErrNoPrivateKey) {
		t.Fatalf("before set: err = %v, want ErrNoPrivateKey", err)
	}
	if err := c.SetPrivateKey("  "); err == nil {
		t.Fatal("SetPrivateKey accepted blank key")
	}
	if err := c.SetPrivateKey(" secret \n"); err != nil {
		t.Fatal(err)
	}
	got, err := c.PrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	if got != "secret" {
		t.Errorf("PrivateKey = %q, want %q", got, "secret")
	}

	// A different key pair must not see this key.
	other := c
	other.PublicKey = "otherpub"
	if _, err := other.PrivateKey(); !errors.Is(err, ErrNoPrivateKey) {
		t.Errorf("other key pair: err = %v, want ErrNoPrivateKey", err)
	}

	if err := c.DeletePrivateKey(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PrivateKey(); !errors.Is(err, ErrNoPrivateKey) {
		t.Errorf("after delete: err = %v, want ErrNoPrivateKey", err)
	}
	if err := c.DeletePrivateKey(); err != nil {
		t.Errorf("deleting missing key: %v", err)
	}
}

func TestPrivateKeyKeyringFailure(t *testing.T) {
	keyring.MockInitWithError(errors.New("keyring locked"))
	_, err := validConfig().PrivateKey()
	if err == nil || errors.Is(err, ErrNoPrivateKey) || !strings.Contains(err.Error(), "keyring locked") {
		t.Fatalf("err = %v, want wrapped keyring failure", err)
	}
}
