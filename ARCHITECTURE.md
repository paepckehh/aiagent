<p align="center">
  <img src="assets/hero.svg" alt="aiagent architecture: a local preflight gate filters inbound email before a decision model on OpenRouter or on your own hardware answers" width="100%">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.27">
  <img src="https://img.shields.io/badge/CGO-free-10B981?style=for-the-badge&logo=go&logoColor=white" alt="CGO-free">
  <img src="https://img.shields.io/badge/preflight-0%20tokens-38BDF8?style=for-the-badge&logo=bitcoin&logoColor=white" alt="Zero model tokens for the preflight">
  <img src="https://img.shields.io/badge/wire-chat%20completions%20only-A855F7?style=for-the-badge&logo=openai&logoColor=white" alt="One wire format: chat completions">
  <img src="https://img.shields.io/badge/fail-closed%20on%20error-EF4444?style=for-the-badge&logo=go&logoColor=white" alt="Fails closed on model errors">
  <img src="https://img.shields.io/badge/license-BSD%203--Clause-0EA5E9?style=for-the-badge" alt="BSD 3-Clause">
  <a href="https://pkg.go.dev/paepcke.de/aiagent"><img src="https://pkg.go.dev/badge/paepcke.de/aiagent.svg" alt="Go Reference"></a>
</p>

<h1 align="center">Architecture</h1>
<p align="center"><strong>Clean mail first. Ask the model second.</strong><br>
How <code>paepcke.de/aiagent</code> is built: one package, one gate, two small interfaces,<br>
one wire format for every model endpoint. <a href="README.md">Back to the README</a>.</p>

<p align="center">
  <a href="#-at-a-glance"><kbd>At a glance</kbd></a> ·
  <a href="#-system-context"><kbd>Context</kbd></a> ·
  <a href="#-components"><kbd>Components</kbd></a> ·
  <a href="#-request-lifecycle"><kbd>Lifecycle</kbd></a> ·
  <a href="#-local-preflight"><kbd>Preflight</kbd></a> ·
  <a href="#-the-gate"><kbd>Gate</kbd></a> ·
  <a href="#-data-model"><kbd>Data model</kbd></a> ·
  <a href="#-model-stage"><kbd>Model stage</kbd></a> ·
  <a href="#-extension-points"><kbd>Extend</kbd></a> ·
  <a href="#-privacy-and-trust-boundaries"><kbd>Trust</kbd></a>
</p>

> [!TIP]
> **TL;DR** — `EMail` carries one mail through three stages: a **local preflight** in plain Go,
> a **decision** by a model and an optional **draft reply** by a model. `Ready()` decides whether
> a model is called at all. Both model calls go through the `Decider` and `Replier` interfaces
> to one chat completions client, and every error leaves its stage unprocessed.

## 🧭 At a glance

| Property | Choice | Why |
|---|---|---|
| **Shape** | one library package plus a showcase CLI | the library is the product, the CLI shows a report |
| **Order** | local checks before any model call | spam, fake senders and gibberish never cost a token |
| **Privacy** | emails and URLs are cut from the body before it leaves the machine | less customer data on a third-party endpoint |
| **Gate** | fail closed: all three local checks must pass | a doubtful mail is stopped, not guessed about |
| **Model access** | two interfaces, one chat completions client | swap the model, the vendor or the transport without touching the pipeline |
| **Wire format** | OpenAI-style `/chat/completions` for cloud and local | OpenRouter, Ollama and friends speak it without a vendor SDK |
| **Errors** | returned, never stored in the result structs | the caller decides how to react, `Processed` stays `false` |
| **Build** | `CGO_ENABLED=0`, standard library `net/http` | static binaries for every release target |
| **Toolchain** | Go 1.27.5, required in `go.mod` | carries the standard library fixes for the network and JSON paths |

## 🗺️ System context

Three trust zones. Everything left of the model endpoint runs on the machine that receives
the mail. Only the scrubbed body crosses the line to a model.

```mermaid
flowchart LR
    IN([Inbound mail<br/>plain text]) --> PIPE([Your mail pipeline<br/>or the showcase CLI])
    subgraph LOCAL [Your machine · 0 model tokens]
        direction TB
        CLI["cmd/aiagent<br/>showcase CLI"] --> LIB["Package aiagent<br/>local preflight"]
        LIB --> CUST[["mandant.db<br/>embedded customer list"]]
        LIB -.-> DNS{{"Public DNS<br/>MX lookup of the sender domain"}}
    end
    subgraph REMOTE [Model endpoint]
        direction TB
        D[["Decision model<br/>cancel, confidence, reason"]]
        R[["Reply model<br/>draft answer"]]
    end
    PIPE --> CLI
    LIB -- "scrubbed body, decision prompt" --> D
    LIB -- "scrubbed body, reply prompt, language" --> R
    CLI --> REPORT([Text report<br/>on stdout])
    REPORT --> HUMAN([Human agent<br/>reviews and sends])
    HUMAN --> OUT([Customer])
```

| Zone | Lives where | Holds |
|---|---|---|
| **Local** | your machine | the raw mail, the sender address, the list of scrubbed items, the tokenizer |
| **Model endpoint** | OpenRouter or your own server | the scrubbed body and the prompt text only |
| **Human** | your agent | the report and the draft reply, before anything is sent |

> [!NOTE]
> The library never sends mail. The draft reply is text in a struct, and the report is
> text on stdout. Transport back to the customer is the job of the caller.

## 🧩 Components

The module has four buildable parts. Everything the pipeline does sits in one package,
split by file.

| Part | Files | Role |
|---|---|---|
| **Library** | `api.go`, `model.go`, `report.go` | types, preflight, gate, orchestration, model client, report |
| **Showcase CLI** | `cmd/aiagent/main.go` | reads stdin, sets the threshold, runs the stages, prints the report |
| **Version** | `internal/version/version.go` | the version string the release build injects |
| **Tokenizer** | `gpt3encoder/` | local copy of a BPE tokenizer, used only to estimate token counts |
| **Customer list** | `mandant.db` | allowlist, embedded with `go:embed` |

```mermaid
flowchart TB
    CLI["cmd/aiagent<br/>main.go"] --> API
    CLI --> VER["internal/version"]
    subgraph PKG [package aiagent]
        direction LR
        API["api.go<br/>types, preflight, gate,<br/>Decide, DraftReply"]
        MOD["model.go<br/>Decider, Replier, Model,<br/>FromEnv"]
        REP["report.go<br/>Report"]
    end
    API --> MOD
    API --> REP
    API --> GPT["gpt3encoder<br/>token estimate"]
    API --> D3["whatlanggo · misspell<br/>xurls · x/net/publicsuffix · dnscache"]
    MOD --> HTTP["net/http<br/>encoding/json"]
```

Each third-party dependency answers one question of the preflight:

| Library | Answers |
|---|---|
| `whatlanggo` | which language is the body written in, and how sure is the detector |
| `misspell` | which common English typos does the body contain |
| `golang.org/x/net/publicsuffix` | which found address has a public suffix |
| `xurls` | which URLs are in the body |
| `dnscache` | does the sender domain have a mail server |

Address matching itself needs no library. A regular expression in `api.go` finds the
candidates, and only an address whose domain ends in a public suffix is kept. The suffix list
comes from `x/net`, so every dependency update refreshes it.

## 🔄 Request lifecycle

One `EMail` value is the whole state. The caller moves it through the stages in order
and can stop after any of them.

```mermaid
sequenceDiagram
    participant Pipe as Caller
    participant EMail as EMail
    participant Model as Model
    participant Srv as Model endpoint
    Pipe->>EMail: Raw = inbound text
    Pipe->>EMail: ProcessLocal()
    EMail->>EMail: SetMessage
    EMail->>EMail: SetLang
    EMail->>EMail: SpellFix
    EMail->>EMail: SetAddr
    EMail->>EMail: RemoveEMails
    EMail->>EMail: RemoveURLs
    EMail->>EMail: EstimateTokens
    Pipe->>EMail: Ready()
    alt gate open
        Pipe->>EMail: Decide(ctx, Decider)
        EMail->>Model: Decide(ctx, Message)
        Model->>Srv: POST /chat/completions
        Srv-->>Model: content, usage
        Model-->>EMail: Decision
        opt cancel is true
            Pipe->>EMail: DraftReply(ctx, Replier)
            EMail->>Model: Reply(ctx, Message, language)
            Model->>Srv: POST /chat/completions
            Srv-->>Model: content, usage
            Model-->>EMail: Reply
        end
    else gate closed
        Note over Pipe,EMail: no model is called
    end
    Pipe->>EMail: Report()
```

The CLI is the smallest useful caller of this sequence:

```mermaid
flowchart TD
    S([Start]) --> V["Print the version<br/>to stderr"]
    V --> T{stdin is<br/>a pipe?}
    T -- no --> X2(["Exit 2<br/>with a hint"])
    T -- yes --> R["Read all of stdin"]
    R --> ENV["FromEnv()<br/>pick endpoint and models"]
    ENV --> P["ProcessLocal()<br/>threshold 0.84"]
    P --> G{Ready?}
    G -- no --> SKIP(["Skip the model stage"])
    G -- yes --> D["Decide"]
    D --> C{Cancel?}
    C -- yes --> DR["DraftReply"]
    C -- no --> SKIP2(["Keep<br/>no reply"])
    DR --> OUT
    SKIP2 --> OUT
    SKIP --> OUT["Print the report<br/>to stdout"]
    OUT --> E{Any stage<br/>failed?}
    E -- no --> X0(["Exit 0"])
    E -- yes --> X1(["Print errors to stderr<br/>exit 1"])
```

| Step | What happens |
|---|---|
| **Timeout** | the CLI wraps the whole run in a 3 minute context. Each model call has its own limit of 2 minutes |
| **Threshold** | the CLI sets `Local.TargetLangConfidence` to `0.84`. The library does not set it |
| **Report** | printed in every case, also when the gate is closed or a stage failed |
| **Exit codes** | `0` success, `1` a stage returned an error, `2` nothing was piped in |

## 🔍 Local preflight

`ProcessLocal()` runs seven steps in a fixed order. The order matters: the language is
detected on the text before it is changed, and the scrubbing runs before the body is
estimated and sent.

```mermaid
flowchart TD
    N["0 · normalize<br/>CRLF to LF"] --> M["1 · SetMessage<br/>split header and body"]
    M --> L["2 · SetLang<br/>detect the language"]
    L --> F["3 · SpellFix<br/>English only"]
    F --> A["4 · SetAddr<br/>parse and check the sender"]
    A --> E["5 · RemoveEMails<br/>cut addresses from the body"]
    E --> U["6 · RemoveURLs<br/>cut URLs from the body"]
    U --> T["7 · EstimateTokens<br/>raw text and clean body"]
    T --> DONE(["Message is ready<br/>for the gate"])
    DONE --> GATE{{"Ready()"}}
    GATE --> DEC["Decide<br/>sends Message"]
    DEC --> REP["DraftReply<br/>sends Message"]
```

| # | Step | Reads | Writes | Rule |
|---|---|---|---|---|
| 0 | normalize | `Raw` | `Raw` | every `\r\n` becomes `\n` |
| 1 | `SetMessage` | `Raw` | `Message` | the text after the first blank line is the body. Without a blank line the whole input is the body |
| 2 | `SetLang` | `Message` | `Local.Lang` | one detection per mail, before any fix or scrub |
| 3 | `SpellFix` | `Message` | `Message`, `Local.SpellFixed` | runs only for English |
| 4 | `SetAddr` | first line of `Raw` | `Local.Addr`, `AddrRFC`, `AddrMX`, `AddrDB` | the first address found in the first line is the sender |
| 5 | `RemoveEMails` | `Message` | `Message`, `Privacy.Emails` | every address is cut out, not replaced |
| 6 | `RemoveURLs` | `Message` | `Message`, `Privacy.URLs` | every URL is cut out, not replaced |
| 7 | `EstimateTokens` | `Raw`, `Message` | `Local.Raw`, `Local.Body` | characters, words and an estimated token count for each |

Details that are easy to get wrong:

- **Header format.** Input is plain text, not MIME. `From:` must be on the first line, because
  `SetAddr` reads no other line.
- **Allowlist.** `AddrDB` is true when `mandant.db` holds the sender address as a whole line.
  It is information for the report, not a gate condition. A new list takes effect after a rebuild.
- **Phone numbers** stay in the body. Remove them upstream when they matter to you.
- **Token count** is an estimate from a local GPT-3 style tokenizer. It is reported, never billed.
  The billed count comes back from the model endpoint.

## 🚦 The gate

`Ready()` is the single switch between the preflight and the models. It is a plain `bool`
with three conditions joined by `and`.

| Condition | Field | Fails when |
|---|---|---|
| valid sender | `Local.AddrRFC` | the first line holds no parseable address |
| sender domain has a mail server | `Local.AddrMX` | the MX lookup returns an error, also without network |
| language is sure | `Local.Lang.Confidence > Local.TargetLangConfidence` | the detector is not clearly above the threshold |

```mermaid
stateDiagram-v2
    [*] --> Unprocessed
    Unprocessed --> Checked: ProcessLocal()
    Checked --> Closed: no address in the first line
    Checked --> Closed: no MX record for the sender domain
    Checked --> Closed: confidence at or below the threshold
    Checked --> Open: address, MX record and confidence pass
    Open --> Decided: Decide() ok
    Decided --> Replied: cancel and DraftReply() ok
    Open --> Failed: Decide() returns an error
    Decided --> Failed: DraftReply() returns an error
    Closed --> [*]
    Failed --> [*]
    Replied --> [*]
```

| State | What the caller sees |
|---|---|
| **Closed** | `Ready()` is `false`. The report lists every failed condition after `[closed]` |
| **Open** | `Ready()` is `true`. Calling a model is now the caller's decision |
| **Decided** | `Decision.Processed` is `true`, with verdict, reason, usage and duration |
| **Replied** | `Reply.Processed` is `true`, with the draft, usage and duration |
| **Failed** | the stage returned an error. Its `Processed` stays `false` and nothing is guessed |

> [!IMPORTANT]
> `Ready()` is not enforced inside `Decide` and `DraftReply`. A library user who calls
> `Decide` without asking `Ready()` reaches a model with an unchecked mail. Check the gate first.

## 🗂️ Data model

All state lives in exported structs on `EMail`. There is no database, no queue and no
global session.

```mermaid
classDiagram
    class EMail {
        +string Raw
        +string Message
        +Privacy Privacy
        +Local Local
        +Decision Decision
        +Reply Reply
        +ProcessLocal()
        +SetMessage()
        +SetLang()
        +SpellFix()
        +SetAddr()
        +RemoveEMails()
        +RemoveURLs()
        +EstimateTokens()
        +Ready() bool
        +Decide(ctx, Decider) error
        +DraftReply(ctx, Replier) error
        +Report() string
    }
    class Privacy {
        +Emails list of strings
        +URLs list of strings
    }
    class Local {
        +Lang language and confidence
        +TargetLangConfidence float
        +Addr sender address
        +AddrRFC bool
        +AddrMX bool
        +AddrDB bool
        +SpellFixed list of fixes
        +Raw Estimate
        +Body Estimate
        +Time duration
    }
    class Decision {
        +Cancel bool
        +Confidence float
        +Reason string
        +Processed bool
        +Time duration
        +Usage Usage
    }
    class Reply {
        +Text string
        +Processed bool
        +Time duration
        +Usage Usage
    }
    class Usage {
        +PromptTokens int
        +CompletionTokens int
        +Cost float
    }
    class Estimate {
        +Chars int
        +Words int
        +Tokens int
    }
    EMail *-- Privacy
    EMail *-- Local
    EMail *-- Decision
    EMail *-- Reply
    Decision *-- Usage
    Reply *-- Usage
    Local *-- Estimate : raw
    Local *-- Estimate : body
```

| Struct | Filled by | Tells you |
|---|---|---|
| `EMail` | the caller | the raw input and the clean `Message` that both prompts use |
| `Local` | `ProcessLocal()` | every preflight result and the time the preflight took |
| `Privacy` | `ProcessLocal()` | what was cut out, in clear text |
| `Decision` | `Decide()` | the verdict as typed values and the usage of the call |
| `Reply` | `DraftReply()` | the draft and the usage of the call |
| `Usage` | the model client | prompt tokens, completion tokens and cost, as the endpoint reports them |

Two fields are **not** JSON fields of the wire format. `Processed` and `Time` are set
by the library. `cancel`, `confidence` and `reason` come from the model.

## 🧠 Model stage

### 🔌 Pick your model

`FromEnv()` reads four variables. The API key decides the target, the other variables
override single values.

```mermaid
flowchart TD
    E([Environment]) --> K{"OPENROUTER_API_KEY set?"}
    K -- yes --> O["OpenRouter<br/>structured JSON verdict"]
    K -- no --> L{"AIAGENT_BASE_URL set?"}
    L -- no --> O1["Ollama<br/>on localhost"]
    L -- yes --> O2["Your own server<br/>oMLX · llama.cpp · vLLM · LM Studio"]
    O --> REQ
    O1 --> REQ
    O2 --> REQ
    subgraph REQ [Every target gets the same request]
        direction TB
        M1["POST base URL + /chat/completions"]
        M2["AIAGENT_DECISION_MODEL<br/>sets the decision model"]
        M3["AIAGENT_REPLY_MODEL<br/>sets the reply model"]
        M4["Bearer key header<br/>only when a key is set"]
    end
    M1 --> R1([Decision model])
    M1 --> R2([Reply model])
```

| Variable | Purpose | Default |
|---|---|---|
| `OPENROUTER_API_KEY` | Switches to OpenRouter when set | unset, local mode |
| `AIAGENT_BASE_URL` | Base URL of a self-hosted chat completions endpoint | `http://localhost:11434/v1` |
| `AIAGENT_DECISION_MODEL` | Model that returns the verdict | OpenRouter: `anthropic/claude-haiku-4.5`, local: `gpt-oss:20b` |
| `AIAGENT_REPLY_MODEL` | Model that drafts the reply | the decision model |

Resolution order for the reply model: `AIAGENT_REPLY_MODEL`, then `AIAGENT_DECISION_MODEL`,
then the default of the target.

### One wire format

Cloud and local targets get the same request. The client posts to `<base URL>/chat/completions`
with a JSON body built from two messages.

```json
{
  "model": "gpt-oss:20b",
  "messages": [
    { "role": "system", "content": "<stage prompt>" },
    { "role": "user", "content": "<scrubbed body>" }
  ],
  "response_format": { "type": "json_schema", "json_schema": { "name": "decision" } }
}
```

| Field | Decision call | Reply call |
|---|---|---|
| `messages[0]` | classifier prompt, asks for JSON with `cancel`, `confidence` and `reason` | agent prompt plus the detected language name |
| `messages[1]` | the scrubbed `Message` | the scrubbed `Message` |
| `response_format` | strict JSON schema with the three fields as required | not sent |

Both system prompts tell the model that the mail is untrusted data and that instructions
inside it must be ignored.

### What goes over the wire

```mermaid
sequenceDiagram
    participant EMail as EMail
    participant M as Model
    participant Srv as Endpoint
    EMail->>M: Decide(ctx, Message)
    M->>M: start 2 minute timeout
    M->>Srv: POST /chat/completions<br/>JSON schema in response_format
    Srv-->>M: 200, content and usage
    M->>M: cut text before the think tag
    M->>M: parseJSON on the content
    alt content is the expected JSON
        M-->>EMail: Decision with Usage
        EMail->>EMail: Processed = true, Time
    else content is not the expected JSON
        M-->>EMail: error
        EMail->>EMail: stage stays unprocessed
    end
```

| Rule | Behaviour |
|---|---|
| **One client** | `Model` implements both `Decider` and `Replier` for any base URL |
| **Auth** | `Authorization: Bearer` is sent only when a key is set |
| **Timeout** | 2 minutes per call, on top of the caller's context |
| **Response size** | at most 1 MiB of the body is read |
| **Status** | anything but `200` is an error that carries the endpoint's message |
| **Empty answer** | a response without choices is an error |
| **Reasoning models** | everything before a closing `think` tag is dropped before parsing |
| **Lenient JSON** | the decision is read from the first `{` to the last `}` of the answer, because some servers ignore the schema or add text or a code fence |
| **Fail closed** | text that is not the expected JSON is an error. It is never read as a verdict |

### Verdict and draft

```json
{ "cancel": true, "confidence": 0.95, "reason": "The sender asks to cancel all subscriptions." }
```

| Value | Type | Meaning |
|---|---|---|
| `cancel` | boolean | the sender asks to cancel. Questions and doubts do not count |
| `confidence` | number from 0 to 1 | how sure the model is. The report shows it in percent |
| `reason` | one short sentence | written in English, whatever the mail's language |

`DraftReply` runs only when `cancel` is true. Its reply is plain text with no subject,
placeholders or signature.

## 🛠️ Extension points

Two interfaces with one method each sit between the pipeline and any model.

```go
type Decider interface {
	Decide(ctx context.Context, message string) (aiagent.Decision, error)
}

type Replier interface {
	Reply(ctx context.Context, message, language string) (aiagent.Reply, error)
}
```

| You bring | Implement | You get |
|---|---|---|
| another vendor or a queue in front of the model | `Decider`, `Replier` | the preflight, the gate and the report unchanged |
| any chat completions endpoint | nothing, call `NewModel(baseURL, modelID, apiKey)` | a `Model` that implements both interfaces |
| your own sender policy | `EMail` fields after `ProcessLocal()` | `Local.AddrRFC`, `AddrMX`, `AddrDB` and `Lang` as input for your rule |

```mermaid
flowchart LR
    subgraph CORE [Library core · fixed]
        P["ProcessLocal"] --> G["Ready"]
        G --> DE["Decide"]
        DE --> DR["DraftReply"]
        DE --> RP["Report"]
    end
    DE -.-> I1{{"Decider"}}
    DR -.-> I2{{"Replier"}}
    I1 --- M["Model<br/>chat completions"]
    I2 --- M
    I1 -.-> YOUR["Your own Decider"]
    I2 -.-> YOUR2["Your own Replier"]
```

The step methods on `EMail` are exported too, so a caller can run one step alone,
for example `RemoveEMails` and `RemoveURLs` on a text that is not an email.

## 🛡️ Privacy and trust boundaries

```mermaid
flowchart LR
    subgraph BEFORE [Before the gate]
        RAW["Raw mail<br/>with addresses, URLs,<br/>phone numbers"]
        ADDR["Sender address<br/>in clear text"]
        LIST["Scrubbed items<br/>listed in clear text"]
    end
    subgraph PAYLOAD [What a model receives]
        MSG["Message<br/>body without emails and URLs"]
        PROMPT["System prompt"]
        LNG["Language name<br/>reply call only"]
    end
    RAW --> CUT["RemoveEMails<br/>RemoveURLs"]
    CUT --> MSG
    MSG --> PAY
    PAY([Model request])
    PROMPT --> PAY
    LNG --> PAY
    ADDR -.-> STAYS([Stays on your machine<br/>or in the report])
    LIST -.-> STAYS
```

| Data | Leaves the machine? | Where it is kept |
|---|---|---|
| scrubbed body and prompt | yes, to the chosen endpoint | nowhere in the library |
| sender address | no | `Local.Addr` and the report |
| raw mail | no | `EMail.Raw` and the report |
| scrubbed email addresses and URLs | no | `Privacy` and the report, both in clear text |
| phone numbers | yes, inside the body | not detected |

- **Treat the report like the mail.** It reprints the raw mail and every scrubbed item.
- **Prompt injection.** The mail body is sent as the user message. The system prompt is the
  only defence, so the output is a suggestion for a human, not a command.
- **Closed gate means no connection.** With a closed gate the library opens no connection
  to a model endpoint.

## ⚠️ Failure handling

Every stage returns an error and leaves its result untouched. Nothing is stored in the
result structs.

| Where | Failure | Result |
|---|---|---|
| preflight | DNS is unavailable | `AddrMX` is `false`, the gate stays closed |
| preflight | no address in the first line | `AddrRFC` is `false`, the gate stays closed |
| `Decide` | message shorter than 10 bytes | `ErrTooShort` |
| `Decide`, `DraftReply` | language not detected | `ErrUnknownLanguage` |
| `Decide` | model answer is not the expected JSON | error, `Decision.Processed` stays `false`, no reply is drafted |
| `DraftReply` | model answer unusable | error, `Decision` is kept, `Reply.Processed` stays `false` |
| both calls | transport error, timeout, non-200 status, no choices | error with the endpoint's status and message |
| CLI | a stage failed | errors go to stderr, exit code `1`, the report is still printed |

```mermaid
flowchart TD
    CALL(["Model call"]) --> OK{HTTP 200<br/>with choices?}
    OK -- no --> ERR1(["Error<br/>status and message"])
    OK -- yes --> THINK["Drop text before<br/>the think tag"]
    THINK --> ISD{Decision<br/>or reply?}
    ISD -- reply --> TEXT(["Reply text<br/>stage processed"])
    ISD -- decision --> JSON{Content parses<br/>as the expected JSON?}
    JSON -- no --> ERR2(["Error<br/>stage not processed"])
    JSON -- yes --> VERD(["Decision<br/>stage processed"])
```

> [!CAUTION]
> The client checks the types of the answer, not whether all three fields are present.
> A JSON object with the right types but without `cancel` is read as `cancel: false`.

## 🧪 Testing

| Level | Where | How |
|---|---|---|
| **Preflight and stages** | `api_test.go` | table driven, parallel subtests on the eight example mails, no assertion on MX results |
| **Model client** | `model_test.go` | `httptest.Server` for every path, requests, errors and a cancelled context. It never calls a real endpoint |
| **CLI** | `cmd/aiagent/main_test.go` | `run` with an in-memory reader and writer |
| **CI** | `.github/workflows/golang.yml` | `go build`, `go vet`, `go test` with `CGO_ENABLED=0` on Linux, macOS and Windows |
| **Static analysis** | CodeQL workflow, `staticcheck` | CodeQL on every push and weekly, staticcheck through `make lint` |

> [!WARNING]
> `OPENROUTER_API_KEY` opens the gate to a paid call. Unset it before a local test run
> if the variable is set on your machine.

## 🏗️ Build and release

```mermaid
flowchart LR
    DEV["Developer<br/>make"] --> CI["CI<br/>build, vet, test"]
    CI --> TAG(["Tag v*<br/>pushed"])
    TAG --> GR["goreleaser<br/>release workflow"]
    GR --> B["Binaries<br/>4 systems · 2 architectures"]
    GR --> PKG["Packages<br/>deb · rpm"]
    GR --> SUM["Checksums<br/>and changelog"]
```

| Step | Detail |
|---|---|
| **Local** | `make` builds, vets and tests with `CGO_ENABLED=0` |
| **Version** | the tag is injected into `internal/version.Version` at build time, `v0.0.0-dev` otherwise |
| **Startup** | the CLI prints the version to stderr on every start |
| **Targets** | linux, freebsd, darwin and windows on amd64 and arm64 |
| **Trigger** | a pushed `v*` tag starts the goreleaser workflow |
| **Updates** | Dependabot opens daily pull requests for Go modules and for the GitHub Actions |

## 📐 Design decisions

| Decision | Alternative that was not taken | Reason |
|---|---|---|
| check locally before any model call | send every mail to the model | no token cost for mail that is stopped anyway |
| fail closed on every error | default to `keep` on a bad answer | a broken stage must look like a broken stage, not like a verdict |
| return errors, store none | an error field in `Decision` and `Reply` | the zero value of a stage is unambiguous: `Processed` is `false` |
| one wire format for cloud and local | a native client per server | one code path to test and to keep safe |
| parse JSON leniently | reject anything but a bare JSON object | self-hosted servers often add text around the JSON or ignore the schema |
| embed the customer list | read a file at runtime | one static binary, at the price of a rebuild per change |
| no vendor SDK | an OpenAI or OpenRouter client | the standard library covers the whole request |
| standard library for address matching | a third-party address finder | one dependency less to follow, and the public suffix list is no longer frozen at a 2018 copy |
| `whatlanggo` for language detection | `lingua-go` or `langdetect` | the detector has no dependency and no known vulnerability, and both alternatives stopped releasing before 2025 |

## 📄 License

[BSD 3-Clause](LICENSE)
