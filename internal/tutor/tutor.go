// Package tutor orchestrates the adaptive tutoring conversation: it builds
// the system prompt for the current block/drill, sends turns to the LLM,
// parses drill verdicts, and compresses history to stay within budget.
package tutor

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/bonajo/agent-se/internal/curriculum"
	"github.com/bonajo/agent-se/internal/llm"
	"github.com/bonajo/agent-se/internal/session"
)

// SessionTokenCap is the hard per-session guardrail (keeps BYOK cost tiny).
const SessionTokenCap = 60_000

// historyLimit is how many recent turns we keep verbatim before summarizing.
const historyLimit = 12

var (
	verdictRe = regexp.MustCompile(`(?m)^\s*VERDICT:\s*(pass|partial|fail)\s*$`)
	nextRe    = regexp.MustCompile(`(?m)^\s*NEXT:\s*$`)
	doneRe    = regexp.MustCompile(`(?m)^\s*SESSION COMPLETE\s*$`)
)

// Result is the outcome of one learner turn.
type Result struct {
	Reply   string
	Verdict string // drill verdict, if any
	Done    bool   // tutor declared the session complete
}

// Chatter is anything that can complete a chat turn (llm.Client in prod,
// a fake in tests).
type Chatter interface {
	Chat(ctx context.Context, system string, history []llm.Message) (string, error)
}

// Tutor drives one learner session.
type Tutor struct {
	Client Chatter
	State  *session.State
}

// New builds a Tutor with a fresh token budget on the given client.
func New(client *llm.Client, st *session.State) *Tutor {
	client.Budget = &llm.Budget{Cap: SessionTokenCap}
	return &Tutor{Client: client, State: st}
}

// SystemPrompt builds the tutor system prompt for the current phase.
func (t *Tutor) SystemPrompt() string {
	var b strings.Builder
	b.WriteString("You are the tutor in agent-se, a 30-minute interactive terminal lesson on agentic software engineering. ")
	b.WriteString("Be concise, concrete, and Socratic: short paragraphs, one question at a time, adapt to the learner's level. ")
	b.WriteString("The session has a hard 30-minute budget; keep moving. ")
	switch t.State.Phase {
	case session.PhaseIntro:
		b.WriteString("\n\nPhase: intro/calibration. Ask 3 quick questions one at a time to gauge the learner's experience with agents (tools used, biggest frustration, what they want from the session). When calibration is done, say you'll start block 1 and end your reply with a final line exactly: NEXT:")
	case session.PhaseBlock:
		if t.State.BlockIdx < len(curriculum.Blocks) {
			blk := curriculum.Blocks[t.State.BlockIdx]
			fmt.Fprintf(&b, "\n\nPhase: concept block %d/4. %s When you have covered the block, end your reply with a final line exactly: NEXT:", t.State.BlockIdx+1, blk.SystemPrompt)
		}
	case session.PhaseDrill:
		if t.State.BlockIdx < len(curriculum.Blocks) {
			drills := curriculum.DrillsFor(curriculum.Blocks[t.State.BlockIdx].ID)
			if t.State.DrillIdx < len(drills) {
				d := drills[t.State.DrillIdx]
				fmt.Fprintf(&b, "\n\nPhase: scored drill %d/1 for this block. Present this drill to the learner exactly once: %q ", t.State.DrillIdx+1, d.Prompt)
				fmt.Fprintf(&b, "\nWhen the learner answers, evaluate it against this rubric: %s ", d.Rubric)
				fmt.Fprintf(&b, "\nGive brief feedback, then you MUST end your reply with a final line exactly like: %s pass|partial|fail", curriculum.VerdictLine)
			}
		}
	case session.PhaseOutro:
		b.WriteString("\n\nPhase: outro. Summarize the learner's drill results, give a personalized do/don't checklist for working with agents, and list 3-5 recommended readings from this list: ")
		for _, r := range curriculum.Readings {
			b.WriteString("\n- " + r)
		}
		b.WriteString("\nEnd your reply with a final line exactly: SESSION COMPLETE")
	}
	return b.String()
}

// HandleUser processes one learner turn. It parses machine-readable markers
// (VERDICT/NEXT/SESSION COMPLETE) out of the tutor reply, advances the state
// machine accordingly, and persists nothing itself (the caller saves state).
func (t *Tutor) HandleUser(ctx context.Context, input string) (Result, error) {
	var res Result
	t.State.History = append(t.State.History, llm.Message{Role: "user", Content: input})
	history := t.compress()
	reply, err := t.Client.Chat(ctx, t.SystemPrompt(), history)
	if err != nil {
		return res, err
	}
	if m := verdictRe.FindStringSubmatch(reply); m != nil {
		res.Verdict = m[1]
		reply = verdictRe.ReplaceAllString(reply, "")
	}
	if doneRe.MatchString(reply) {
		res.Done = true
		reply = doneRe.ReplaceAllString(reply, "")
	}
	next := nextRe.MatchString(reply)
	reply = strings.TrimSpace(nextRe.ReplaceAllString(reply, ""))
	res.Reply = reply
	// Never persist an empty assistant turn: providers reject empty-content
	// assistant messages with a 400 on the next request.
	if reply != "" {
		t.State.History = append(t.State.History, llm.Message{Role: "assistant", Content: reply})
	}
	if res.Verdict != "" {
		t.recordVerdict(res.Verdict)
	} else if next && t.State.Phase != session.PhaseDrill {
		t.advance()
	} else if res.Done {
		t.State.Phase = session.PhaseDone
		t.State.Done = true
	}
	return res, nil
}

// recordVerdict stores the verdict for the current drill and advances phase.
func (t *Tutor) recordVerdict(verdict string) {
	if t.State.Phase != session.PhaseDrill || t.State.BlockIdx >= len(curriculum.Blocks) {
		return
	}
	drills := curriculum.DrillsFor(curriculum.Blocks[t.State.BlockIdx].ID)
	if t.State.DrillIdx >= len(drills) {
		return
	}
	d := drills[t.State.DrillIdx]
	t.State.Scores[d.ID] = verdict
	t.advance()
}

// Advance moves the state machine to the next phase/block.
func (t *Tutor) advance() {
	switch t.State.Phase {
	case session.PhaseIntro:
		t.State.Phase = session.PhaseBlock
		t.State.BlockIdx = 0
	case session.PhaseBlock:
		t.State.Phase = session.PhaseDrill
		t.State.DrillIdx = 0
	case session.PhaseDrill:
		if t.State.BlockIdx+1 < len(curriculum.Blocks) {
			t.State.BlockIdx++
			t.State.Phase = session.PhaseBlock
			t.State.DrillIdx = 0
		} else {
			t.State.Phase = session.PhaseOutro
		}
	case session.PhaseOutro:
		t.State.Phase = session.PhaseDone
		t.State.Done = true
	}
}

// compress keeps the most recent turns and summarizes the rest to bound cost.
func (t *Tutor) compress() []llm.Message {
	h := t.State.History
	if len(h) <= historyLimit {
		return h
	}
	recent := h[len(h)-historyLimit:]
	older := h[:len(h)-historyLimit]
	var sb strings.Builder
	for _, m := range older {
		sb.WriteString(m.Role + ": " + m.Content + "\n")
	}
	summary := llm.Message{Role: "user", Content: "[Earlier conversation summary: " + truncate(sb.String(), 2000) + "]"}
	return append([]llm.Message{summary}, recent...)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
