package main

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"closed gate", "Subject: Hello\n\nPlease cancel my subscription", "Skipped: the gate is closed"},
		{"unknown language", "1234567890", "Language          : unknown"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("OPENROUTER_API_KEY", "")
			var out strings.Builder
			if err := run(t.Context(), strings.NewReader(test.input), &out); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), test.want) {
				t.Errorf("report is missing %q:\n%s", test.want, out.String())
			}
		})
	}
}

func TestRunReportsUnreadableInput(t *testing.T) {
	t.Parallel()
	want := errors.New("stdin is closed")
	if err := run(t.Context(), failingReader{want}, io.Discard); !errors.Is(err, want) {
		t.Errorf("run() error = %v, want %v", err, want)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) {
	return 0, r.err
}
