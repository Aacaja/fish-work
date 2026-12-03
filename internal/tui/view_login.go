package tui

import (
	"strings"

	"windiag/internal/disguise"
	"windiag/internal/reader"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m *AppModel) updateLogin(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	switch k {
	case "tab", "down":
		m.loginInputs[m.loginFocus].Blur()
		m.loginFocus = (m.loginFocus + 1) % len(m.loginInputs)
		m.loginInputs[m.loginFocus].Focus()
		return m, nil
	case "shift+tab", "up":
		m.loginInputs[m.loginFocus].Blur()
		m.loginFocus = (m.loginFocus - 1 + len(m.loginInputs)) % len(m.loginInputs)
		m.loginInputs[m.loginFocus].Focus()
		return m, nil
	case "enter":
		if m.loginFocus < len(m.loginInputs)-1 {
			m.loginInputs[m.loginFocus].Blur()
			m.loginFocus++
			m.loginInputs[m.loginFocus].Focus()
			return m, nil
		}
		if m.loginBusy {
			return m, nil
		}
		server := strings.TrimSpace(m.loginInputs[0].Value())
		user := strings.TrimSpace(m.loginInputs[1].Value())
		pass := m.loginInputs[2].Value()
		if server == "" {
			m.loginErr = "endpoint url required"
			return m, nil
		}
		if !strings.HasPrefix(server, "http://") && !strings.HasPrefix(server, "https://") {
			server = "https://" + server
			m.loginInputs[0].SetValue(server)
		}
		if user == "" || pass == "" {
			m.loginErr = "account & credential required"
			return m, nil
		}
		m.loginBusy = true
		m.loginErr = ""
		return m, m.cmdLogin(server, user, pass)
	}

	var cmd tea.Cmd
	m.loginInputs[m.loginFocus], cmd = m.loginInputs[m.loginFocus].Update(msg)
	return m, cmd
}

func (m *AppModel) viewLogin() string {
	dim := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	norm := lipgloss.NewStyle().Foreground(lipgloss.Color("250"))
	hi := lipgloss.NewStyle().Foreground(lipgloss.Color("255")).Bold(true)
	errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("167"))
	if m.cfg.LowColorMode {
		dim = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
		norm = lipgloss.NewStyle().Foreground(lipgloss.Color("7"))
		hi = lipgloss.NewStyle().Foreground(lipgloss.Color("15"))
		errStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	}

	var b []string
	b = append(b, dim.Render(reader.TruncateWidth("Microsoft Windows [Version 10.0.22631.4460]", m.width)))
	b = append(b, dim.Render(reader.TruncateWidth("C:\\Users\\Admin> windiag --connect-remote", m.width)))
	b = append(b, disguise.RenderDivider(m.width, m.cfg.LowColorMode))
	b = append(b, "")
	b = append(b, hi.Render("  Remote Telemetry Sync Authentication (Memory-Only Session)"))
	b = append(b, "")

	labels := []string{"  Endpoint : ", "  Account  : ", "  Password : "}
	for i, in := range m.loginInputs {
		lbl := norm.Render(labels[i])
		if i == m.loginFocus {
			lbl = hi.Render("> " + strings.TrimSpace(labels[i]) + " ")
		}
		b = append(b, lbl+in.View())
	}

	b = append(b, "")
	if m.loginBusy {
		b = append(b, dim.Render("  [INFO] Authenticating remote endpoint..."))
	} else if m.loginErr != "" {
		b = append(b, errStyle.Render("  [WARN] "+m.loginErr))
	} else {
		b = append(b, dim.Render("  [INFO] Enter to sign in | Tab switch field | ` Standby | Ctrl+X Exit"))
	}

	b = append(b, "")
	b = append(b, dim.Render("  Storage mode: RAM-only (zero local files written)"))
	return strings.Join(b, "\n")
}
