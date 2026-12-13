package tui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/byitkc/psatui/internal/config"
	"github.com/byitkc/psatui/internal/tui/theme"
)

const defaultSite = "na.myconnectwise.net"

// setupValues backs the form fields; huh writes through these pointers.
type setupValues struct {
	site, companyID, publicKey, privateKey, clientID string
}

// setupForm is the first-run (and reconnect) credentials form.
type setupForm struct {
	values *setupValues
	form   *huh.Form
	errMsg string
	styles theme.Styles
}

func required(name string) func(string) error {
	return func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New(name + " is required")
		}
		return nil
	}
}

func newSetupForm(cfg config.Config, privateKey, errMsg string, st theme.Styles) *setupForm {
	v := &setupValues{
		site:       cfg.Site,
		companyID:  cfg.CompanyID,
		publicKey:  cfg.PublicKey,
		privateKey: privateKey,
		clientID:   cfg.ClientID,
	}
	if v.site == "" {
		v.site = defaultSite
	}
	desc := "Use your own member API keys (PSA: My Account > API Keys).\nThe private key is stored in your OS keyring, never on disk."
	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Site").Description("PSA host, e.g. na.myconnectwise.net").
				Value(&v.site).Validate(required("site")),
			huh.NewInput().Title("Company ID").Description("The company you log in to PSA with").
				Value(&v.companyID).Validate(required("company ID")),
			huh.NewInput().Title("Public key").
				Value(&v.publicKey).Validate(required("public key")),
			huh.NewInput().Title("Private key").EchoMode(huh.EchoModePassword).
				Value(&v.privateKey).Validate(required("private key")),
			huh.NewInput().Title("Client ID").Description("ConnectWise developer clientId").
				Value(&v.clientID).Validate(required("client ID")),
		).Title("Connect to ConnectWise PSA").Description(desc),
	).WithShowHelp(true)
	s := &setupForm{values: v, form: form, errMsg: errMsg}
	s.setTheme(st)
	return s
}

func (s *setupForm) setTheme(st theme.Styles) {
	s.styles = st
	s.form = s.form.WithTheme(huh.ThemeFunc(func(bool) *huh.Styles { return huh.ThemeCharm(st.IsDark) }))
}

func (s *setupForm) resize(width int) {
	s.form = s.form.WithWidth(min(width, 80))
}

func (s *setupForm) config() config.Config {
	return config.Config{
		Site:      s.values.site,
		CompanyID: s.values.companyID,
		PublicKey: s.values.publicKey,
		ClientID:  s.values.clientID,
	}
}

// update forwards msg to the form.
func (s *setupForm) update(msg tea.Msg) tea.Cmd {
	f, cmd := s.form.Update(msg)
	if form, ok := f.(*huh.Form); ok {
		s.form = form
	}
	return cmd
}

func (s *setupForm) view() string {
	var b strings.Builder
	if s.errMsg != "" {
		b.WriteString(s.styles.Error.Render("Could not connect: " + s.errMsg))
		b.WriteString("\n\n")
	}
	b.WriteString(s.form.View())
	return b.String()
}

func (m *Model) updateSetup(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.setup.update(msg)
	switch m.setup.form.State {
	case huh.StateAborted:
		return m, tea.Quit
	case huh.StateCompleted:
		cfg := m.setup.config()
		key := strings.TrimSpace(m.setup.values.privateKey)
		if err := cfg.Validate(); err != nil {
			m.setup = newSetupForm(cfg, key, err.Error(), m.styles)
			m.layout()
			return m, m.setup.form.Init()
		}
		m.d.Config = cfg
		m.screen = scrConnecting
		return m, m.connect(cfg, key, true)
	}
	return m, cmd
}
