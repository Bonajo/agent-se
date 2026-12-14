package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	s := New()
	s.Phase = PhaseDrill
	s.BlockIdx = 2
	s.Scores["drill-loop"] = ScorePass
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".agent-se", "state.json")); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Phase != PhaseDrill || loaded.BlockIdx != 2 || loaded.Scores["drill-loop"] != ScorePass {
		t.Fatalf("round trip mismatch: %+v", loaded)
	}

	if err := Reset(); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); !os.IsNotExist(err) {
		t.Fatalf("want ErrNotExist after reset, got %v", err)
	}
}
