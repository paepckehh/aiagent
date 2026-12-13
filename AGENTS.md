# AGENTS.md

Go module `paepcke.de/aiagent`: a library that filters subscription-cancel emails locally before any paid model call, plus a showcase CLI. Model calls go to OpenRouter or to a self-hosted chat completions endpoint. There is no other rule file; README.md, ARCHITECTURE.md, CONTRIBUTING.md and SECURITY.md are the other project docs.

## Layout

- `api.go`: types, the local preflight and the `Decide` / `DraftReply` orchestration on `EMail`.
- `model.go`: the `Decider` and `Replier` interfaces, the chat completions client `Model` and the environment setup `FromEnv`.
- `report.go`: the text report.
- `cmd/aiagent/`: the showcase CLI. `test.sh` there is the maintainer's personal harness with hardcoded proxy and key file paths.
- `gpt3encoder/`: a local copy of `samber/go-gpt-3-encoder` (BPE tokenizer). Its README and LICENSE belong to the upstream project. The library uses it only to estimate token counts.
- `mandant.db`: the customer allowlist, embedded with `go:embed`.
- `golang.org/x/net/publicsuffix`: the only package used from `x/net`. Address matching is a regular expression in `api.go`; a found address counts only when its domain ends in a public suffix.
- `example-email{1..8}.txt`: sample inputs. They are also test fixtures.
- `assets/`: `hero.svg`, the gopher mascots and the logo. `hero.svg` inlines the logo as a data URI.
- `.summary.txt`: a stale line-count snapshot. Do not treat it as documentation.

## Commands

- **Build, vet, test:** `make` runs `go build ./...`, `go test ./...` and `go vet ./...` with `CGO_ENABLED=0`.
- **Lint:** `make lint` adds `staticcheck ./...`. It needs `staticcheck`, which is not in `go.mod`.
- **Format:** `make fmt` runs `gofmt -w -s .` and rewrites files.
- **Run the showcase:** `make run` pipes `example-email1.txt` through the CLI. It calls a live model endpoint.
- **Tests with the race detector:** `CGO_ENABLED=1 go test -race ./...`. CI runs the tests with `CGO_ENABLED=0`.
- **Releases:** goreleaser, triggered by a `v*` tag.

Makefile traps:
- The CLI reads stdin, so start it with a pipe or input redirection.
- `OPENROUTER_API_KEY` is often already set on a developer machine. Any CLI or test run that opens the gate then makes a paid call. Unset it to stay local.

## Input format and pipeline

Input is plain text piped on stdin, not MIME:

```
From:    <sender address>
To:      <recipient>
Subject: <text>

<body>
```

- **Header and body:** `SetMessage` splits at the first blank line. The body is the message. Input without a blank line is used whole as the message.
- **Sender address:** `SetAddr` reads only the first line and takes the first address found. The second header line is never read.
- **Network:** `SetAddr` calls `dnscache.LookupMX`, so the preflight needs DNS. Without it, `AddrMX` is false and the gate stays closed.
- **Gate:** `Ready()` requires a valid sender, an MX record and a language confidence strictly above `Local.TargetLangConfidence`. The library does not set that threshold, so library users must set it. The CLI uses 0.84.
- **Language detection:** it runs on the body before spell-fixing and scrubbing. Spell-fixing runs for English only.
- **Scrubbing:** email addresses and URLs are removed from the body, not replaced, and are listed in clear text in `Privacy`. Phone numbers are not removed.
- **Allowlist:** `AddrDB` is true when `mandant.db` contains the sender address as a whole line. A change takes effect only after a rebuild.

Model stage:

- **Endpoint choice:** `FromEnv` selects OpenRouter when `OPENROUTER_API_KEY` is non-empty. Otherwise it uses `AIAGENT_BASE_URL`, by default the Ollama endpoint.
- **One wire format:** both targets are called with the same chat completions request. There is no separate Ollama native client.
- **Decision:** the request sends a JSON schema in `response_format`. `parseJSON` also accepts fenced JSON and text around the JSON, because some self-hosted servers ignore the schema.
- **Reasoning models:** `answer` drops everything before a closing `think` tag.
- **Errors:** `Decide` and `DraftReply` return errors and leave the stage unprocessed. There are no errors stored in the result structs.
- **Fail closed:** an unparseable verdict is an error. The stage is then not marked processed and no reply is drafted.

## Testing approach

- Tests are in `api_test.go` and `model_test.go`, one per source file, as table-driven tests with parallel subtests.
- `model_test.go` uses `httptest.Server` and never calls a real endpoint.
- `api_test.go` reads the example emails from the package directory and does not assert on MX results.

## Conventions

- **Comments:** the code carries only the package doc comment and the `go:embed` directive.
- **Dependencies:** keep the model client on `net/http` and the standard library. Do not add a vendor SDK.
- **Imports:** aliased to short names where the name would collide, for example `lang` for `whatlanggo`.
- **Env names:** provider settings use the `AIAGENT_` prefix. The OpenRouter key keeps the name OpenRouter documents.
- **README:** it must not describe the project's history. Describe what the code does now.
- **ARCHITECTURE.md:** it describes the code as it is now, with diagrams. Update it together with a change to the pipeline, the gate, the data model or the model client.
