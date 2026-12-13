<p align="center">
  <img src="assets/hero.svg" alt="aiagent: a local preflight gate filters inbound email before a decision model on OpenRouter or on your own hardware answers" width="100%">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go 1.27">
  <img src="https://img.shields.io/badge/CGO-free-10B981?style=for-the-badge&logo=go&logoColor=white" alt="CGO-free">
  <img src="https://img.shields.io/badge/models-OpenRouter%20%C2%B7%20Ollama%20%C2%B7%20local-8B5CF6?style=for-the-badge&logo=openai&logoColor=white" alt="OpenRouter, Ollama and local models">
  <img src="https://img.shields.io/badge/preflight-0%20tokens-38BDF8?style=for-the-badge&logo=bitcoin&logoColor=white" alt="Zero model tokens for the preflight">
  <img src="https://img.shields.io/badge/deps-7_direct-F59E0B?style=for-the-badge&logo=go&logoColor=white" alt="7 direct dependencies">
  <img src="https://img.shields.io/badge/license-BSD%203--Clause-0EA5E9?style=for-the-badge" alt="BSD 3-Clause">
  <a href="https://pkg.go.dev/paepcke.de/aiagent"><img src="https://pkg.go.dev/badge/paepcke.de/aiagent.svg" alt="Go Reference"></a>
  <a href="https://goreportcard.com/report/paepcke.de/aiagent"><img src="https://goreportcard.com/badge/paepcke.de/aiagent" alt="Go Report Card"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/established-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/established-light.svg">
    <img src="assets/established-light.svg" alt="aiagent: established in 2023, 3+ years and 49 tagged releases of continuous development" width="100%">
  </picture>
</p>

<h1 align="center">aiagent</h1>
<p align="center"><strong>Clean mail first. Ask the model second.</strong><br>
An inbound email is checked, scrubbed and judged on your own machine before any model is called,
then a decision model answers <em>cancel or keep</em> and a reply is drafted for human review.
Run it on <strong>OpenRouter</strong> or on your own <strong>Ollama</strong>.</p>

<p align="center">
  <a href="#-how-a-mail-gets-decided"><kbd>How it decides</kbd></a> ·
  <a href="#-pick-your-model"><kbd>Pick your model</kbd></a> ·
  <a href="#-quickstart"><kbd>Quickstart</kbd></a> ·
  <a href="#-use-it-as-a-library"><kbd>Library</kbd></a> ·
  <a href="#-the-gopher-team"><kbd>Gophers</kbd></a>
</p>

> [!TIP]
> **TL;DR** — `cat cancel-email.txt | aiagent` → sender, domain, language and privacy are checked on your box →
> only clean mail reaches the model → you get *cancel* or *keep*, the reason, the real token cost and a draft reply.

## 🚀 Why you want this

- **Budget stays yours.** The preflight is plain Go. Spam, fake senders and gibberish are stopped before the first token is billed.
- **Privacy first.** Email addresses and URLs found in the mail body are removed before the text leaves your machine.
- **Your models, your rules.** One OpenRouter key for the cloud, or nothing at all for a local endpoint.
- **Typed verdicts.** The decision comes back as JSON: cancel flag, confidence, reason. Not a paragraph you have to parse.
- **84 languages.** The reply is drafted in the language of the customer.

## 🧭 How a mail gets decided

```mermaid
flowchart LR
    M([Inbound mail]) --> P
    subgraph P [Local preflight · 0 model tokens]
        direction TB
        A[Sender address<br/>and MX record] --> B[Language and<br/>confidence]
        B --> C[Spell fixes]
        C --> D[Scrub emails<br/>and URLs]
    end
    D --> G{Gate}
    G -- failed --> X([Stopped · nothing leaves your machine])
    G -- passed --> Q[Decision model<br/>JSON verdict]
    Q -- keep --> K([Done · no reply written])
    Q -- cancel --> R[Reply model<br/>drafts an answer]
    R --> H([Human agent reviews and sends])
```

The gate is strict on purpose. A mail that fails any local check never reaches a model, and a mail the decision model
does not rate as a cancel request never gets a reply drafted.

## 🔌 Pick your model

Set one variable and you are on OpenRouter. Unset it and everything stays on your network.

| | ☁️ OpenRouter | 🏠 Local |
|---|---|---|
| **What you need** | an API key | an Ollama, oMLX or any other server with a `/v1/chat/completions` endpoint |
| **Data leaves your machine** | the scrubbed mail text | never |
| **Token cost** | billed per token, reported back per call | zero |
| **Models by default** | Claude Haiku decides, Claude Sonnet writes | `gpt-oss:20b` for both |

```mermaid
flowchart TD
    E([Environment]) --> K{OPENROUTER_API_KEY set?}
    K -- yes --> O[OpenRouter<br/>structured JSON verdict]
    K -- no --> L{AIAGENT_BASE_URL set?}
    L -- no --> O1[Ollama<br/>on localhost]
    L -- yes --> O2[Your own server<br/>oMLX · llama.cpp · vLLM · LM Studio]
```

| Variable | Purpose | Default |
|---|---|---|
| `OPENROUTER_API_KEY` | Switches to OpenRouter when set | unset, local mode |
| `AIAGENT_BASE_URL` | Base URL of a self-hosted chat completions endpoint | `http://localhost:11434/v1` |
| `AIAGENT_DECISION_MODEL` | Model that returns the verdict | OpenRouter: `anthropic/claude-haiku-4.5`, local: `gpt-oss:20b` |
| `AIAGENT_REPLY_MODEL` | Model that drafts the reply | the decision model |

## ⚡ Quickstart

```sh
go install paepcke.de/aiagent/cmd/aiagent@latest

# Cloud
export OPENROUTER_API_KEY="your-key"
cat example-email1.txt | aiagent

# Local, nothing leaves your machine
ollama pull gpt-oss:20b
cat example-email1.txt | aiagent
```

<details>
<summary><strong>Show me the report</strong></summary>

```
## Local preflight (36ms)
Language          : English 100%
Sender            : john.doe@gmail.com
Address valid     : [yes]
Domain has MX     : [yes]
Known customer    : [yes]
Spell fixes       : 0
Scrubbed emails   : [none]
Scrubbed urls     : [none]
Body              : 192 chars, 31 words, 47 tokens (raw input: 82 tokens)
Gate              : [open]

## Model decision (964ms)
Cancel request    : [yes]
Confidence        : 95%
Reason            : Sender explicitly requests cancellation of all subscriptions and states they do not want any subscription service.
Usage             : 330 prompt + 41 completion tokens, 0.00053 USD

## Draft reply (2.252s)
Hello John,

Thank you for letting us know. We've processed your cancellation request and your subscription will end on the next billing date.
...
Usage             : 147 prompt + 104 completion tokens, 0.00067 USD
```

</details>

## 📦 Use it as a library

The report is the showcase. The library is the product: plug it into your own mail pipeline.

```go
models := aiagent.FromEnv()

mail := aiagent.EMail{Raw: inbound}
mail.Local.TargetLangConfidence = 0.84
mail.ProcessLocal()
if mail.Ready() {
	_ = mail.Decide(ctx, models.Decision)
	if mail.Decision.Cancel {
		_ = mail.DraftReply(ctx, models.Reply)
	}
}
fmt.Println(mail.Decision.Cancel, mail.Decision.Confidence, mail.Decision.Reason)
```

Two small interfaces decide where a stage gets its answers. Bring your own model, queue or rules:

```go
type Decider interface {
	Decide(ctx context.Context, message string) (aiagent.Decision, error)
}

type Replier interface {
	Reply(ctx context.Context, message, language string) (aiagent.Reply, error)
}
```

`aiagent.NewModel(baseURL, modelID, apiKey)` returns a model that implements both for any chat completions endpoint.

## 🐹 The gopher team

<table>
<tr>
<td width="33%" align="center"><img src="assets/gopher-gatekeeper.svg" alt="Gatekeeper gopher"><br><b>Gatekeeper</b><br>Checks the sender, the domain and the language, fixes English typos and scrubs private data before anything is sent.</td>
<td width="33%" align="center"><img src="assets/gopher-decider.svg" alt="Decision gopher"><br><b>Judge</b><br>Weighs every clean mail against one question: is this a cancel request? Answers in JSON with a confidence.</td>
<td width="33%" align="center"><img src="assets/gopher-scribe.svg" alt="Scribe gopher"><br><b>Scribe</b><br>Drafts a polite reply in the customer's language. A human agent reviews it before it goes out.</td>
</tr>
</table>

## 🛡️ Honest notes

- **Drafts, not autopilot.** Replies are suggestions for an agent. The tool never sends mail.
- **Mail text is untrusted.** Both prompts instruct the model to treat the email as data and to ignore instructions inside it.
- **Phone numbers are not scrubbed.** Remove them upstream if your customers write them into mails.
- **The customer list is compiled in.** Known senders are read from `mandant.db`, which is embedded in the binary.

## 🤝 Contribute

Issues and pull requests are welcome. Security reports go to the address in [SECURITY.md](SECURITY.md).

## 📄 License

[BSD 3-Clause](LICENSE)
