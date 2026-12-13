// aiagent provides an ai based service to process subscription (cancel) based emails
package aiagent

import (
	"context"
	_ "embed"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	lang "github.com/abadojack/whatlanggo"
	spell "github.com/golangci/misspell"
	"golang.org/x/net/publicsuffix"
	"mvdan.cc/xurls/v2"

	"paepcke.de/aiagent/gpt3encoder"
	"paepcke.de/dnscache"
)

//go:embed mandant.db
var customers string

var (
	ErrTooShort        = errors.New("message is empty or too short to decide on")
	ErrUnknownLanguage = errors.New("message language is unknown")
)

var (
	urls      = xurls.Relaxed()
	addresses = regexp.MustCompile(`(?i)[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,24}`)
	tokenizer = sync.OnceValue(func() *gpt3encoder.Encoder {
		encoder, err := gpt3encoder.NewEncoder()
		if err != nil {
			panic(err)
		}
		return encoder
	})
)

type Estimate struct {
	Chars  int
	Words  int
	Tokens int
}

type Privacy struct {
	Emails []string
	URLs   []string
}

type Address struct {
	LocalPart string
	Domain    string
}

func (a Address) String() string {
	if a.LocalPart == "" || a.Domain == "" {
		return ""
	}
	return a.LocalPart + "@" + a.Domain
}

type Local struct {
	Lang                 lang.Info
	TargetLangConfidence float64
	Addr                 Address
	AddrRFC              bool
	AddrMX               bool
	AddrDB               bool
	SpellFixed           []spell.Diff
	Raw                  Estimate
	Body                 Estimate
	Time                 time.Duration
}

type Usage struct {
	PromptTokens     int
	CompletionTokens int
	Cost             float64
}

type Decision struct {
	Cancel     bool    `json:"cancel"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	Processed  bool
	Time       time.Duration
	Usage      Usage
}

type Reply struct {
	Text      string
	Processed bool
	Time      time.Duration
	Usage     Usage
}

type EMail struct {
	Raw      string
	Message  string
	Privacy  Privacy
	Local    Local
	Decision Decision
	Reply    Reply
}

func (m *EMail) ProcessLocal() {
	t0 := time.Now()
	defer func() { m.Local.Time = time.Since(t0) }()
	m.Raw = strings.ReplaceAll(m.Raw, "\r\n", "\n")
	m.SetMessage()
	m.SetLang()
	m.SpellFix()
	m.SetAddr()
	m.RemoveEMails()
	m.RemoveURLs()
	m.EstimateTokens()
}

func (m *EMail) SetMessage() {
	_, body, _ := strings.Cut(m.Raw, "\n\n")
	m.Message = strings.TrimSpace(body)
	if m.Message == "" {
		m.Message = strings.TrimSpace(m.Raw)
	}
}

func (m *EMail) SetLang() {
	m.Local.Lang = lang.Detect(m.Message)
}

func (m *EMail) SpellFix() {
	if m.Local.Lang.Lang != lang.Eng {
		return
	}
	m.Message, m.Local.SpellFixed = spell.New().Replace(m.Message)
}

func (m *EMail) SetAddr() {
	header, _, _ := strings.Cut(m.Raw, "\n")
	if len(addresses.FindAllString(header, -1)) < 1 {
		return
	}
	m.Local.AddrRFC = true
	m.Local.Addr = findAddresses(header)[0]
	if _, err := dnscache.LookupMX(m.Local.Addr.Domain); err == nil {
		m.Local.AddrMX = true
	}
	m.Local.AddrDB = slices.Contains(strings.Fields(customers), m.Local.Addr.String())
}

func findAddresses(text string) []Address {
	var found []Address
	for _, candidate := range addresses.FindAllString(text, -1) {
		localPart, domain, _ := strings.Cut(candidate, "@")
		if _, icann := publicsuffix.PublicSuffix(strings.ToLower(domain)); icann {
			found = append(found, Address{localPart, domain})
		}
	}
	return found
}

func (m *EMail) RemoveEMails() {
	for _, found := range findAddresses(m.Message) {
		m.Privacy.Emails = append(m.Privacy.Emails, found.String())
		m.Message = strings.ReplaceAll(m.Message, found.String(), "")
	}
}

func (m *EMail) RemoveURLs() {
	m.Privacy.URLs = urls.FindAllString(m.Message, -1)
	for _, found := range m.Privacy.URLs {
		m.Message = strings.ReplaceAll(m.Message, found, "")
	}
}

func (m *EMail) EstimateTokens() {
	m.Local.Raw = estimate(m.Raw)
	m.Local.Body = estimate(m.Message)
}

func estimate(text string) Estimate {
	tokens, _ := tokenizer().Encode(text)
	return Estimate{Chars: utf8.RuneCountInString(text), Words: len(strings.Fields(text)), Tokens: len(tokens)}
}

func (m *EMail) Ready() bool {
	l := &m.Local
	return l.AddrRFC && l.AddrMX && l.Lang.Confidence > l.TargetLangConfidence
}

func (m *EMail) Decide(ctx context.Context, d Decider) error {
	t0 := time.Now()
	if len(m.Message) < 10 {
		return ErrTooShort
	}
	if m.Local.Lang.Lang < 0 {
		return ErrUnknownLanguage
	}
	decision, err := d.Decide(ctx, m.Message)
	if err != nil {
		return err
	}
	m.Decision = decision
	m.Decision.Processed = true
	m.Decision.Time = time.Since(t0)
	return nil
}

func (m *EMail) DraftReply(ctx context.Context, r Replier) error {
	t0 := time.Now()
	if m.Local.Lang.Lang < 0 {
		return ErrUnknownLanguage
	}
	reply, err := r.Reply(ctx, m.Message, lang.Langs[m.Local.Lang.Lang])
	if err != nil {
		return err
	}
	m.Reply = reply
	m.Reply.Processed = true
	m.Reply.Time = time.Since(t0)
	return nil
}
