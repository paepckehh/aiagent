package aiagent

import (
	"fmt"
	"strings"
	"time"

	"github.com/abadojack/whatlanggo"
)

func (m *EMail) Report() string {
	var b strings.Builder
	l := &m.Local
	fmt.Fprintf(&b, "# AI MESSAGE ANALYSIS REPORT\n\n## Inbound message\n%s\n\n", m.Raw)
	fmt.Fprintf(&b, "## Local preflight (%s)\n", l.Time.Round(time.Millisecond))
	name := "unknown"
	if l.Lang.Lang >= 0 {
		name = whatlanggo.Langs[l.Lang.Lang]
	}
	fmt.Fprintf(&b, "Language          : %s %.0f%%\n", name, l.Lang.Confidence*100)
	fmt.Fprintf(&b, "Sender            : %s\n", l.Addr.String())
	fmt.Fprintf(&b, "Address valid     : %s\n", flag(l.AddrRFC))
	fmt.Fprintf(&b, "Domain has MX     : %s\n", flag(l.AddrMX))
	fmt.Fprintf(&b, "Known customer    : %s\n", flag(l.AddrDB))
	fmt.Fprintf(&b, "Spell fixes       : %d\n", len(l.SpellFixed))
	fmt.Fprintf(&b, "Scrubbed emails   : %s\n", list(m.Privacy.Emails))
	fmt.Fprintf(&b, "Scrubbed urls     : %s\n", list(m.Privacy.URLs))
	fmt.Fprintf(&b, "Body              : %d chars, %d words, %d tokens (raw input: %d tokens)\n", l.Body.Chars, l.Body.Words, l.Body.Tokens, l.Raw.Tokens)
	fmt.Fprintf(&b, "Gate              : %s\n\n", m.gate())
	if !m.Decision.Processed {
		return b.String() + "## Model decision\nSkipped: the gate is closed or the model call failed.\n"
	}
	d := &m.Decision
	fmt.Fprintf(&b, "## Model decision (%s)\n", d.Time.Round(time.Millisecond))
	fmt.Fprintf(&b, "Cancel request    : %s\n", flag(d.Cancel))
	fmt.Fprintf(&b, "Confidence        : %.0f%%\n", d.Confidence*100)
	fmt.Fprintf(&b, "Reason            : %s\n", d.Reason)
	fmt.Fprintf(&b, "Usage             : %s\n", usage(d.Usage))
	if m.Reply.Processed {
		fmt.Fprintf(&b, "\n## Draft reply (%s)\n%s\nUsage             : %s\n", m.Reply.Time.Round(time.Millisecond), m.Reply.Text, usage(m.Reply.Usage))
	} else if m.Decision.Cancel {
		fmt.Fprint(&b, "Draft reply        : none, drafting the reply failed\n")
	} else {
		fmt.Fprint(&b, "Draft reply        : none, the message is not a cancel request\n")
	}
	return b.String()
}

func (m *EMail) gate() string {
	var closed []string
	l := &m.Local
	if !l.AddrRFC {
		closed = append(closed, "no valid sender address in the first line")
	}
	if !l.AddrMX {
		closed = append(closed, "sender domain has no MX record")
	}
	if l.Lang.Confidence <= l.TargetLangConfidence {
		closed = append(closed, "language confidence below threshold")
	}
	if len(closed) == 0 {
		return "[open]"
	}
	return "[closed] " + strings.Join(closed, ", ")
}

func flag(state bool) string {
	return map[bool]string{true: "[yes]", false: "[no]"}[state]
}

func list(items []string) string {
	if len(items) == 0 {
		return "[none]"
	}
	return strings.Join(items, ", ")
}

func usage(u Usage) string {
	return fmt.Sprintf("%d prompt + %d completion tokens, %.5f USD", u.PromptTokens, u.CompletionTokens, u.Cost)
}
