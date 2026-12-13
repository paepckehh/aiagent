package gpt3encoder

import "testing"

func TestEncodeDecode(t *testing.T) {
	t.Parallel()
	encoder, err := NewEncoder()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		text   string
		tokens int
	}{
		{"words", "hello world", 2},
		{"punctuation", "Hello, world!", 4},
		{"umlauts", "ümlaut äÖß", 7},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			tokens, err := encoder.Encode(test.text)
			if err != nil || len(tokens) != test.tokens {
				t.Errorf("Encode(%q) = %d tokens, error %v, want %d tokens", test.text, len(tokens), err, test.tokens)
			}
			if got := encoder.Decode(tokens); got != test.text {
				t.Errorf("Decode(Encode(%q)) = %q, want the original text", test.text, got)
			}
		})
	}
}
