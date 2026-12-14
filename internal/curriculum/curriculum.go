// Package curriculum defines the 30-minute lesson: four concept blocks,
// one scored drill per block, and a curated reading list. Content is a
// guided path over existing high-quality material — we link out, not re-host.
package curriculum

// Block is a concept chunk (~5 minutes).
type Block struct {
	ID           string
	Title        string
	Minutes      int
	SystemPrompt string // tutor instructions for this block
}

// Drill is a scored micro-exercise attached to a block.
type Drill struct {
	ID       string
	BlockID  string
	Prompt   string // what the learner is asked to do
	Rubric   string // scoring rubric given to the tutor LLM
}

// VerdictLine is the machine-readable suffix the tutor must emit on drills.
const VerdictLine = "VERDICT:"

var Blocks = []Block{
	{
		ID:      "loop",
		Title:   "What agents actually do: the loop, tools, and context",
		Minutes: 5,
		SystemPrompt: `You are the tutor in agent-se, a 30-minute interactive CLI lesson on agentic software engineering.
The learner is a developer already experimenting with AI agents.
Current block: "What agents actually do: the loop, tools, and context".
Teach concisely (short paragraphs, no walls of text): the agent loop (observe -> decide -> act), tool use, and the context window as the agent's working memory.
Ask one probing question at a time. Adapt depth to the learner's answers. Keep the whole session moving — you have ~5 minutes for this block.
Do NOT emit a VERDICT line in this block.`,
	},
	{
		ID:      "context",
		Title:   "Context management: what to include, compress, forget",
		Minutes: 5,
		SystemPrompt: `You are the tutor in agent-se. Current block: "Context management: what to include, compress, forget".
Teach concisely: what belongs in the prompt (goal, constraints, relevant files), what to summarize or drop as the session grows, and why context pollution degrades agent performance.
Use a concrete example (e.g., a repo with 200 files). Ask one probing question at a time and adapt to the learner's answers.
Do NOT emit a VERDICT line in this block.`,
	},
	{
		ID:      "planning",
		Title:   "Planning and verification: decomposition, checkpoints, evals",
		Minutes: 5,
		SystemPrompt: `You are the tutor in agent-se. Current block: "Planning and verification: decomposition, checkpoints, evals".
Teach concisely: breaking tasks into verifiable steps, checkpointing agent work (tests, diffs, git commits), and evaluating agent output instead of vibes.
Ask one probing question at a time and adapt to the learner's answers.
Do NOT emit a VERDICT line in this block.`,
	},
	{
		ID:      "failure-modes",
		Title:   "Common failure modes and guardrails",
		Minutes: 5,
		SystemPrompt: `You are the tutor in agent-se. Current block: "Common failure modes and guardrails".
Teach concisely: hallucinated APIs, silent breakage, scope creep, infinite retry loops — and the guardrails for each (tests, sandboxes, diffs, budgets, human checkpoints).
Ask one probing question at a time and adapt to the learner's answers.
Do NOT emit a VERDICT line in this block.`,
	},
}

var Drills = []Drill{
	{
		ID:      "drill-loop",
		BlockID: "loop",
		Prompt:  "Scenario: your agent has failed the same test 6 times in a row, each time 'fixing' a different file. In 3-5 sentences, what is going wrong and what do you change first?",
		Rubric:  "pass = identifies loop/no-feedback problem AND a concrete change (better error signal, smaller step, human checkpoint); partial = one of the two; fail = generic advice like 'try a better model'.",
	},
	{
		ID:      "drill-context",
		BlockID: "context",
		Prompt:  "You must give an agent enough context to refactor a 200-file repo. List the 3-5 things you would include in the prompt/context, and one thing you would deliberately leave out.",
		Rubric:  "pass = includes goal+constraints+relevant files/tests and excludes something irrelevant (full file dumps, unrelated history); partial = only one side; fail = 'paste everything'.",
	},
	{
		ID:      "drill-planning",
		BlockID: "planning",
		Prompt:  "An agent is asked to 'add auth to my app'. Design the verification step(s) you would require before merging its output. Be specific.",
		Rubric:  "pass = concrete verifiable checks (tests, manual login flow, security review of diff) tied to the task; partial = vague 'test it'; fail = 'trust the agent'.",
	},
	{
		ID:      "drill-failure",
		BlockID: "failure-modes",
		Prompt:  "Rapid fire: an agent transcript shows (a) calling a library function that doesn't exist, (b) editing files unrelated to the task, (c) retrying the identical failing command forever. Name the failure mode and the guardrail for each.",
		Rubric:  "pass = all three mapped correctly (hallucination->grounding/tests, scope creep->narrow prompt+diff review, retry loop->budget+error signal); partial = two of three; fail = fewer.",
	},
}

// Readings is the curated outro reading list (link out, don't re-host).
var Readings = []string{
	"Anthropic — Building effective agents: https://www.anthropic.com/engineering/building-effective-agents",
	"Anthropic — Building agentic workflows: https://www.anthropic.com/engineering/building-agentic-workflows",
	"Chip Huyen — Agent Engineering: https://huyenchip.com/2025/01/07/agents.html",
	"SWE-bench — Can language models resolve real-world GitHub issues: https://www.swebench.com/",
	"Simon Willison — Things we learned about LLMs in 2024: https://simonwillison.net/2024/Dec/31/llms-in-2024/",
}

// DrillsFor returns the drills attached to a block.
func DrillsFor(blockID string) []Drill {
	var out []Drill
	for _, d := range Drills {
		if d.BlockID == blockID {
			out = append(out, d)
		}
	}
	return out
}
