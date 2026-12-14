// agent-se is a 30-minute interactive CLI tutor for agentic software
// engineering. You bring your own LLM API key (BYOK).
package main

import (
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/bonajo/agent-se/internal/config"
	"github.com/bonajo/agent-se/internal/llm"
	"github.com/bonajo/agent-se/internal/session"
	"github.com/bonajo/agent-se/internal/tui"
	"github.com/bonajo/agent-se/internal/tutor"
)

func main() {
	reset := flag.Bool("reset", false, "discard saved config and progress, start fresh")
	newSession := flag.Bool("new", false, "start a new session, ignoring saved progress")
	flag.Parse()

	if *reset {
		if err := session.Reset(); err != nil && !os.IsNotExist(err) {
			fatal(err)
		}
	}

	cfg, err := config.Ensure(*reset)
	if err != nil {
		fatal(err)
	}
	key, err := cfg.APIKey()
	if err != nil {
		fatal(err)
	}

	var st *session.State
	if !*newSession {
		st, _ = session.Load()
	}
	if st == nil || st.Done {
		if st != nil && st.Done && !*newSession {
			fmt.Println("Saved session is already complete. Use --new to start again.")
		}
		st = session.New()
	}

	client := llm.New(cfg.Provider, cfg.Model, key, nil)
	t := tutor.New(client, st)

	p := tea.NewProgram(tui.New(t))
	if _, err := p.Run(); err != nil {
		fatal(err)
	}
	if err := st.Save(); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "agent-se:", err)
	os.Exit(1)
}
