package tutor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bonajo/agent-se/internal/llm"
	"github.com/bonajo/agent-se/internal/session"
)

type fakeChatter struct {
	replies []string
	calls   int
	system  string
}

func (f *fakeChatter) Chat(_ context.Context, system string, _ []llm.Message) (string, error) {
	f.system = system
	if f.calls >= len(f.replies) {
		return "", errors.New("no more fake replies")
	}
	r := f.replies[f.calls]
	f.calls++
	return r, nil
}

func newTestTutor(replies ...string) *Tutor {
	st := session.New()
	return &Tutor{Client: &fakeChatter{replies: replies}, State: st}
}

func TestDrillVerdictParsedAndAdvances(t *testing.T) {
	tt := newTestTutor("Good answer — you identified the retry loop.\nVERDICT: pass")
	tt.State.Phase = session.PhaseDrill
	tt.State.BlockIdx = 0
	res, err := tt.HandleUser(context.Background(), "it loops because it gets no error signal")
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != session.ScorePass {
		t.Fatalf("want verdict pass, got %q", res.Verdict)
	}
	if strings.Contains(res.Reply, "VERDICT") {
		t.Fatalf("verdict marker should be stripped from reply: %q", res.Reply)
	}
	if tt.State.Scores["drill-loop"] != session.ScorePass {
		t.Fatalf("score not recorded: %+v", tt.State.Scores)
	}
	// drill on block 0 -> advance to block 1
	if tt.State.Phase != session.PhaseBlock || tt.State.BlockIdx != 1 {
		t.Fatalf("want phase=block idx=1, got %s idx=%d", tt.State.Phase, tt.State.BlockIdx)
	}
}

func TestNextMarkerAdvancesBlockToDrill(t *testing.T) {
	tt := newTestTutor("That covers the loop.\nNEXT:")
	tt.State.Phase = session.PhaseBlock
	tt.State.BlockIdx = 0
	res, err := tt.HandleUser(context.Background(), "ok")
	if err != nil {
		t.Fatal(err)
	}
	if res.Verdict != "" {
		t.Fatalf("unexpected verdict %q", res.Verdict)
	}
	if tt.State.Phase != session.PhaseDrill {
		t.Fatalf("want phase=drill, got %s", tt.State.Phase)
	}
}

func TestSessionCompleteMarksDone(t *testing.T) {
	tt := newTestTutor("Checklist here.\nSESSION COMPLETE")
	tt.State.Phase = session.PhaseOutro
	res, err := tt.HandleUser(context.Background(), "thanks")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Done || !tt.State.Done || tt.State.Phase != session.PhaseDone {
		t.Fatalf("want done state, got done=%v phase=%s", tt.State.Done, tt.State.Phase)
	}
}

func TestSystemPromptReflectsPhase(t *testing.T) {
	tt := newTestTutor()
	tt.State.Phase = session.PhaseBlock
	tt.State.BlockIdx = 1
	sys := tt.SystemPrompt()
	if !strings.Contains(sys, "concept block 2/4") {
		t.Fatalf("system prompt missing block info: %q", sys)
	}
}

func TestCompressKeepsRecentTurns(t *testing.T) {
	tt := newTestTutor()
	for i := 0; i < 30; i++ {
		tt.State.History = append(tt.State.History, llm.Message{Role: "user", Content: strings.Repeat("x", 100)})
	}
	h := tt.compress()
	if len(h) != historyLimit+1 {
		t.Fatalf("want %d messages after compression, got %d", historyLimit+1, len(h))
	}
	if !strings.Contains(h[0].Content, "Earlier conversation summary") {
		t.Fatalf("first message should be the summary, got %q", h[0].Content[:40])
	}
}

func TestMarkerOnlyReplyLeavesNoEmptyAssistantMessage(t *testing.T) {
	tt := newTestTutor("NEXT:")
	tt.State.Phase = session.PhaseIntro
	res, err := tt.HandleUser(context.Background(), "claude, nothing")
	if err != nil {
		t.Fatal(err)
	}
	if res.Reply != "" {
		t.Fatalf("marker-only reply should render empty, got %q", res.Reply)
	}
	for _, m := range tt.State.History {
		if m.Role == "assistant" && strings.TrimSpace(m.Content) == "" {
			t.Fatalf("empty assistant message persisted in history: %+v", tt.State.History)
		}
	}
	// state advanced past intro
	if tt.State.Phase != session.PhaseBlock {
		t.Fatalf("want phase=block, got %s", tt.State.Phase)
	}
}

func TestBudgetExhaustion(t *testing.T) {
	b := &llm.Budget{Cap: 100, Used: 99}
	if b.Remaining() != 1 {
		t.Fatalf("remaining = %d", b.Remaining())
	}
	if !b.Add(strings.Repeat("x", 400), "") { // adds 100 -> exceeded
		t.Fatal("expected cap to be exceeded")
	}
	if b.Remaining() != 0 {
		t.Fatalf("remaining should clamp to 0, got %d", b.Remaining())
	}
}
