// Package tui is the bubbletea terminal interface: a scrollable transcript
// plus a text input, driving the tutor session.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/bonajo/agent-se/internal/curriculum"
	"github.com/bonajo/agent-se/internal/session"
	"github.com/bonajo/agent-se/internal/tutor"
)

var (
	styleTutor = lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Bold(true)
	styleUser  = lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true)
	styleSys   = lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Italic(true)
	styleErr   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	styleBar   = lipgloss.NewStyle().Foreground(lipgloss.Color("13"))
)

type chatLine struct {
	role string // "tutor", "user", "sys", "err"
	text string
}

type replyMsg struct {
	text    string
	verdict string
	done    bool
	err     error
}

// Model is the bubbletea root model.
type Model struct {
	tutor  *tutor.Tutor
	state  *session.State
	vp     viewport.Model
	input  textinput.Model
	lines  []chatLine
	loading bool
	width  int
	height int
	quitting bool
}

// New builds the chat UI model.
func New(t *tutor.Tutor) *Model {
	ti := textinput.New()
	ti.Placeholder = "Type your answer… (ctrl+c to quit)"
	ti.Focus()
	ti.CharLimit = 2000
	ti.Width = 60

	vp := viewport.New(80, 20)

	m := &Model{tutor: t, state: t.State, vp: vp, input: ti}
	m.addLine("sys", "agent-se — 30-minute interactive tutor for agentic software engineering")
	m.addLine("sys", fmt.Sprintf("Session started %s. Progress is saved locally; re-run to resume.", t.State.StartedAt.Format("15:04")))
	m.pushIntro()
	return m
}

func (m *Model) pushIntro() {
	m.addLine("tutor", "Hi! Quick calibration before we start — I'll ask 3 short questions. First: which agent tools have you used, and what's been your biggest frustration with them so far?")
}

func (m *Model) addLine(role, text string) {
	m.lines = append(m.lines, chatLine{role: role, text: text})
	m.renderTranscript()
}

func (m *Model) renderTranscript() {
	var b strings.Builder
	for _, l := range m.lines {
		switch l.role {
		case "tutor":
			b.WriteString(styleTutor.Render("tutor: ") + wrap(l.text, m.width-8) + "\n\n")
		case "user":
			b.WriteString(styleUser.Render("you: ") + wrap(l.text, m.width-8) + "\n\n")
		case "err":
			b.WriteString(styleErr.Render("error: "+l.text) + "\n\n")
		default:
			b.WriteString(styleSys.Render(l.text) + "\n")
		}
	}
	m.vp.SetContent(b.String())
	m.vp.GotoBottom()
}

func wrap(s string, w int) string {
	if w < 20 {
		w = 20
	}
	return lipgloss.NewStyle().Width(w).Render(s)
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return textinput.Blink }

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.vp.Width = msg.Width
		m.vp.Height = msg.Height - 4
		m.input.Width = msg.Width - 4
		m.renderTranscript()
		return m, nil
	case replyMsg:
		m.loading = false
		if msg.err != nil {
			m.addLine("err", msg.err.Error())
			return m, nil
		}
		if msg.text != "" { // marker-only replies render as nothing
			m.addLine("tutor", msg.text)
		}
		if msg.verdict != "" {
			m.addLine("sys", fmt.Sprintf("drill verdict: %s", msg.verdict))
		}
		if msg.done {
			m.state.Done = true
			m.state.Phase = session.PhaseDone
		}
		if err := m.state.Save(); err != nil {
			m.addLine("err", "could not save progress: "+err.Error())
		}
		if m.state.Done {
			m.addLine("sys", "Session complete — thanks for learning with agent-se!")
			return m, tea.Quit
		}
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			m.quitting = true
			_ = m.state.Save()
			return m, tea.Quit
		case "enter":
			if m.loading {
				return m, nil
			}
			text := strings.TrimSpace(m.input.Value())
			if text == "" {
				return m, nil
			}
			m.input.SetValue("")
			m.addLine("user", text)
			m.loading = true
			return m, m.send(text)
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.vp.Height > 0 {
		m.vp, cmd = m.vp.Update(msg)
	}
	return m, cmd
}

func (m *Model) send(text string) tea.Cmd {
	t := m.tutor
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		res, err := t.HandleUser(ctx, text)
		return replyMsg{text: res.Reply, verdict: res.Verdict, done: res.Done, err: err}
	}
}

// View implements tea.Model.
func (m *Model) View() string {
	var b strings.Builder
	bar := m.progressBar()
	b.WriteString(styleBar.Render(bar) + "\n")
	b.WriteString(m.vp.View())
	b.WriteString("\n")
	if m.loading {
		b.WriteString(styleSys.Render("tutor is thinking…") + "\n")
	}
	b.WriteString(m.input.View())
	return b.String()
}

func (m *Model) progressBar() string {
	elapsed := m.state.Elapsed()
	const total = 30 * time.Minute
	pct := int(elapsed * 100 / total)
	if pct > 100 {
		pct = 100
	}
	filled := pct / 5
	bar := strings.Repeat("█", filled) + strings.Repeat("░", 20-filled)
	phase := string(m.state.Phase)
	block := ""
	if m.state.BlockIdx < len(curriculum.Blocks) {
		block = curriculum.Blocks[m.state.BlockIdx].Title
	}
	return fmt.Sprintf("[%s] %3d%%  elapsed %02d:%02d / 30:00  phase: %s  %s", bar, pct, int(elapsed.Minutes()), int(elapsed.Seconds())%60, phase, truncateStr(block, 40))
}

func truncateStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
