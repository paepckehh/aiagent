package aiagent

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/abadojack/whatlanggo"
)

func TestProcessLocal(t *testing.T) {
	t.Parallel()
	tests := []struct {
		file    string
		lang    string
		sender  string
		fixes   int
		emails  int
		urls    int
		removed []string
	}{
		{"example-email1.txt", "English", "john.doe@gmail.com", 0, 0, 0, nil},
		{"example-email2.txt", "German", "erika.mustermann@t-online.de", 0, 0, 0, nil},
		{"example-email3.txt", "German", "erika.mustermann@t-online.de", 0, 2, 2, []string{"erna@badmail.de", "erna@myprivateEmail.de", "https://facebook.com/erna-koeln-moers", "https://twitter.com/@erna-koeln-moers"}},
		{"example-email4.txt", "Mandarin", "hu.wen@gmail.com", 0, 0, 0, nil},
		{"example-email6.txt", "English", "", 3, 0, 0, nil},
		{"example-email7.txt", "Spanish", "marie@gmail.com", 0, 0, 0, nil},
		{"example-email8.txt", "English", "", 0, 0, 0, nil},
	}
	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			t.Parallel()
			raw, err := os.ReadFile(test.file)
			if err != nil {
				t.Fatal(err)
			}
			m := EMail{Raw: string(raw)}
			m.ProcessLocal()
			l := &m.Local
			if whatlanggo.Langs[l.Lang.Lang] != test.lang {
				t.Errorf("language = %q, want %q", whatlanggo.Langs[l.Lang.Lang], test.lang)
			}
			if l.Addr.String() != test.sender || l.AddrRFC != (test.sender != "") {
				t.Errorf("sender = %q, valid = %v, want %q", l.Addr.String(), l.AddrRFC, test.sender)
			}
			if len(l.SpellFixed) != test.fixes {
				t.Errorf("spell fixes = %d, want %d", len(l.SpellFixed), test.fixes)
			}
			if len(m.Privacy.Emails) != test.emails || len(m.Privacy.URLs) != test.urls {
				t.Errorf("scrubbed emails = %v, urls = %v", m.Privacy.Emails, m.Privacy.URLs)
			}
			for _, item := range test.removed {
				if strings.Contains(m.Message, item) {
					t.Errorf("message still contains %q", item)
				}
			}
			if strings.Contains(m.Message, "Subject:") {
				t.Error("message still contains the subject line")
			}
			if l.Body.Tokens == 0 || l.Body.Words == 0 || l.Body.Chars == 0 || l.Raw.Tokens <= l.Body.Tokens {
				t.Errorf("estimates = %+v, raw = %+v", l.Body, l.Raw)
			}
			if l.Time <= 0 {
				t.Error("preflight time was not recorded")
			}
		})
	}
}

func TestProcessLocalDegenerateInput(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		raw     string
		message string
		sender  string
	}{
		{"empty", "", "", ""},
		{"single line", "Please cancel my subscription", "Please cancel my subscription", ""},
		{"crlf header", "From: a@b.com\r\nSubject: Bye\r\n\r\nCancel it", "Cancel it", "a@b.com"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			m := EMail{Raw: test.raw}
			m.ProcessLocal()
			if m.Message != test.message {
				t.Errorf("message = %q, want %q", m.Message, test.message)
			}
			if m.Local.Addr.String() != test.sender {
				t.Errorf("sender = %q, want %q", m.Local.Addr.String(), test.sender)
			}
		})
	}
}

func TestSetAddrMatchesWholeCustomerLines(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		sender string
		known  bool
	}{
		{"john.doe@gmail.com", true},
		{"nobody@gmail.com", false},
	} {
		m := EMail{Raw: "From: " + test.sender + "\nSubject: Bye\n\nCancel it"}
		m.ProcessLocal()
		if m.Local.AddrDB != test.known {
			t.Errorf("sender %q known customer = %v, want %v", test.sender, m.Local.AddrDB, test.known)
		}
	}
}

func TestFindAddresses(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		text string
		want []string
	}{
		{"several, case kept", "Jane@Gmail.com\n\nWrite to john.doe@gmail.com", []string{"Jane@Gmail.com", "john.doe@gmail.com"}},
		{"no public suffix", "jane@mail.localhost", nil},
		{"none", "From: Jane\n\nCancel it", nil},
	} {
		var got []string
		for _, address := range findAddresses(test.text) {
			got = append(got, address.String())
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: addresses = %v, want %v", test.name, got, test.want)
		}
	}
}

func TestEstimate(t *testing.T) {
	t.Parallel()
	got := estimate("Hello, world!")
	if got.Chars != 13 || got.Words != 2 || got.Tokens == 0 {
		t.Errorf("estimate = %+v", got)
	}
}

func TestReady(t *testing.T) {
	t.Parallel()
	m := EMail{}
	m.Local.TargetLangConfidence = 0.84
	if m.Ready() {
		t.Error("zero value is ready")
	}
	m.Local.AddrRFC, m.Local.AddrMX = true, true
	m.Local.Lang.Confidence = 0.84
	if m.Ready() {
		t.Error("ready at the threshold, want strictly above")
	}
	m.Local.Lang.Confidence = 0.85
	if !m.Ready() {
		t.Error("not ready with valid sender and confident language")
	}
}

type fakeModel struct {
	message string
	lang    string
}

func (f *fakeModel) Decide(_ context.Context, message string) (Decision, error) {
	f.message = message
	return Decision{Cancel: true, Usage: Usage{PromptTokens: 7}}, nil
}

func (f *fakeModel) Reply(_ context.Context, message, language string) (Reply, error) {
	f.lang = language
	return Reply{Text: "Dear customer"}, nil
}

func TestDecideAndDraftReply(t *testing.T) {
	t.Parallel()
	model := &fakeModel{}
	m := EMail{Message: "Please cancel my subscription now"}
	m.Local.Lang.Lang = whatlanggo.Eng
	if err := m.Decide(t.Context(), model); err != nil {
		t.Fatal(err)
	}
	if !m.Decision.Processed || !m.Decision.Cancel || m.Decision.Usage.PromptTokens != 7 || m.Decision.Time <= 0 {
		t.Errorf("decision = %+v", m.Decision)
	}
	if model.message != m.Message {
		t.Error("the model did not receive the scrubbed message")
	}
	if err := m.DraftReply(t.Context(), model); err != nil {
		t.Fatal(err)
	}
	if !m.Reply.Processed || m.Reply.Text != "Dear customer" || model.lang != "English" {
		t.Errorf("reply = %+v, language = %q", m.Reply, model.lang)
	}
	if report := m.Report(); !strings.Contains(report, "Cancel request    : [yes]") || !strings.Contains(report, "Dear customer") {
		t.Errorf("report is missing the decision or the reply:\n%s", report)
	}
}

func TestDecideRejectsUnusableMessages(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		message string
		lang    whatlanggo.Lang
		want    error
	}{
		{"empty", "", whatlanggo.Eng, ErrTooShort},
		{"too short", "cancel?", whatlanggo.Eng, ErrTooShort},
		{"unknown language", "Please cancel my subscription", -1, ErrUnknownLanguage},
		{"afrikaans", "Ek wil my intekening kanselleer", whatlanggo.Afr, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			m := EMail{Message: test.message}
			m.Local.Lang.Lang = test.lang
			if err := m.Decide(t.Context(), &fakeModel{}); !errors.Is(err, test.want) {
				t.Errorf("Decide() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestReportOfClosedGate(t *testing.T) {
	t.Parallel()
	m := EMail{Raw: "From: nobody@nowhere\nSubject: Hello\n\nPlease cancel my subscription"}
	m.Local.TargetLangConfidence = 0.84
	m.ProcessLocal()
	report := m.Report()
	if m.Ready() || !strings.Contains(report, "Gate              : [closed]") || !strings.Contains(report, "Skipped") {
		t.Errorf("report of a closed gate:\n%s", report)
	}
}

func TestDraftReplyRejectsUnknownLanguage(t *testing.T) {
	t.Parallel()
	model := &fakeModel{}
	m := EMail{Message: "Please cancel my subscription"}
	m.Local.Lang.Lang = -1
	if err := m.DraftReply(t.Context(), model); !errors.Is(err, ErrUnknownLanguage) {
		t.Errorf("DraftReply() error = %v, want %v", err, ErrUnknownLanguage)
	}
	if model.lang != "" || m.Reply.Processed {
		t.Errorf("the model was asked to reply in an unknown language, reply = %+v", m.Reply)
	}
}

func TestReportOfUnknownLanguage(t *testing.T) {
	t.Parallel()
	m := EMail{Raw: "1234567890"}
	m.ProcessLocal()
	if m.Local.Lang.Lang >= 0 {
		t.Fatalf("language = %d, want an unknown language", m.Local.Lang.Lang)
	}
	if report := m.Report(); !strings.Contains(report, "Language          : unknown 0%") {
		t.Errorf("report of an unknown language:\n%s", report)
	}
}

type brokenModel struct{}

var errBroken = errors.New("reply model is down")

func (*brokenModel) Decide(_ context.Context, _ string) (Decision, error) {
	return Decision{Cancel: true}, nil
}

func (*brokenModel) Reply(_ context.Context, _, _ string) (Reply, error) {
	return Reply{}, errBroken
}

func TestReportOfFailedReplyDraft(t *testing.T) {
	t.Parallel()
	m := EMail{Message: "Please cancel my subscription"}
	m.Local.Lang.Lang = whatlanggo.Eng
	model := &brokenModel{}
	if err := m.Decide(t.Context(), model); err != nil {
		t.Fatal(err)
	}
	if err := m.DraftReply(t.Context(), model); !errors.Is(err, errBroken) {
		t.Fatalf("DraftReply() error = %v, want %v", err, errBroken)
	}
	if report := m.Report(); !strings.Contains(report, "Draft reply        : none, drafting the reply failed") {
		t.Errorf("report of a failed reply draft:\n%s", report)
	}
}
