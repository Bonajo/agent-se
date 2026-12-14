// Package session holds the resumable state of a tutoring session,
// persisted as JSON in ~/.agent-se/state.json.
package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/bonajo/agent-se/internal/llm"
)

// Phase of the 30-minute flow.
type Phase string

const (
	PhaseIntro Phase = "intro"
	PhaseBlock Phase = "block"
	PhaseDrill Phase = "drill"
	PhaseOutro Phase = "outro"
	PhaseDone  Phase = "done"
)

// Drill verdicts.
const (
	ScorePass    = "pass"
	ScorePartial = "partial"
	ScoreFail    = "fail"
)

// State is the persisted session state.
type State struct {
	Phase     Phase             `json:"phase"`
	BlockIdx  int               `json:"block_idx"` // index into curriculum.Blocks
	DrillIdx  int               `json:"drill_idx"` // index into drills of current block
	Scores    map[string]string `json:"scores"`    // drill ID -> verdict
	History   []llm.Message     `json:"history"`
	StartedAt time.Time         `json:"started_at"`
	UpdatedAt time.Time         `json:"updated_at"`
	Done      bool              `json:"done"`
}

func statePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".agent-se", "state.json"), nil
}

// New returns a fresh state.
func New() *State {
	now := time.Now()
	return &State{
		Phase:     PhaseIntro,
		Scores:    map[string]string{},
		StartedAt: now,
		UpdatedAt: now,
	}
}

// Load reads saved state; returns nil if none exists.
func Load() (*State, error) {
	p, err := statePath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Save persists the state atomically enough for a CLI (write temp + rename).
func (s *State) Save() error {
	p, err := statePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	s.UpdatedAt = time.Now()
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Reset deletes saved state.
func Reset() error {
	p, err := statePath()
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// Elapsed returns time since the session started.
func (s *State) Elapsed() time.Duration {
	return time.Since(s.StartedAt)
}
