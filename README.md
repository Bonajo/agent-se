# agent-se

A 30-minute interactive CLI tutor for **agentic software engineering**. You bring your own LLM API key (BYOK); the tutor adapts to your level, runs four concept blocks with scored micro-drills, and ends with a personalized checklist and reading list.

## Install

Download a single binary from [GitHub Releases](../../releases), or build from source:

```sh
go install github.com/bonajo/agent-se@latest
```

## Usage

```sh
export ANTHROPIC_API_KEY=...   # or OPENAI_API_KEY, or MISTRAL_API_KEY
agent-se                       # start or resume your session
agent-se --new                 # start a fresh 30-minute session
agent-se --reset               # discard saved config and progress
```

On first run you pick a provider (Anthropic, OpenAI, or Mistral) and model. If the provider's env var isn't set, setup offers to store the API key locally in `~/.agent-se/config.json` (written with `0600`; the env var always takes precedence if both exist). Progress is saved to `~/.agent-se/state.json` after every turn, so you can quit and resume anytime.

## The 30-minute flow

| Time | Phase |
|---|---|
| 0:00 | Calibration quiz (3 questions) |
| 0:03 | Block 1: the agent loop, tools, context |
| 0:08 | Drill 1: debugging an agent stuck in a retry loop |
| 0:10 | Block 2: context management |
| 0:13 | Drill 2: what goes into the prompt |
| 0:16 | Block 3: planning & verification |
| 0:19 | Drill 3: designing a verification step |
| 0:22 | Block 4: failure modes & guardrails |
| 0:27 | Drill 4: spot the anti-pattern |
| 0:29 | Personalized checklist + readings |

Each drill is scored pass/partial/fail against a rubric by the tutor LLM; weak spots show up in your final checklist.

## Design notes

- **BYOK**: your key never leaves your machine except to the provider you chose. A hard per-session token budget (~60k tokens) keeps cost under ~$0.10 on small models.
- **Adaptive**: the system prompt changes per phase; conversation history is summarized once it grows past 12 turns.
- **Resumable**: state is plain JSON in `~/.agent-se/`.
- **Single binary**: Go + bubbletea; releases via goreleaser for linux/darwin/windows.

## Development

```sh
go build ./... && go test ./...
```

Commits follow [Conventional Commits](https://www.conventionalcommits.org/).
