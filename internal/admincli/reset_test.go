package admincli

import (
	"bytes"
	"strings"
	"testing"
)

func TestReadPasswordFromPipe(t *testing.T) {
	var out bytes.Buffer
	got, err := ReadPassword(strings.NewReader("correct-horse\n"), &out, -1)
	if err != nil {
		t.Fatal(err)
	}
	if got != "correct-horse" {
		t.Fatal(got)
	}
	if strings.Contains(out.String(), "correct-horse") {
		t.Fatal("password echoed")
	}
}

func TestReadPasswordEmpty(t *testing.T) {
	_, err := ReadPassword(strings.NewReader(""), ioDiscard{}, -1)
	if err == nil {
		t.Fatal("empty stdin accepted")
	}
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }
