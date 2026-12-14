package curriculum

import "testing"

func TestEveryBlockHasADrill(t *testing.T) {
	for _, b := range Blocks {
		if len(DrillsFor(b.ID)) == 0 {
			t.Errorf("block %q has no drill", b.ID)
		}
	}
}

func TestDrillReferencesKnownBlock(t *testing.T) {
	ids := map[string]bool{}
	for _, b := range Blocks {
		ids[b.ID] = true
	}
	for _, d := range Drills {
		if !ids[d.BlockID] {
			t.Errorf("drill %q references unknown block %q", d.ID, d.BlockID)
		}
		if d.Prompt == "" || d.Rubric == "" {
			t.Errorf("drill %q missing prompt or rubric", d.ID)
		}
	}
}

func TestBlocksCoverThirtyMinutes(t *testing.T) {
	total := 0
	for _, b := range Blocks {
		total += b.Minutes
	}
	if total != 20 {
		t.Errorf("concept blocks total %d min, want 20 (rest is drills/outro)", total)
	}
}
