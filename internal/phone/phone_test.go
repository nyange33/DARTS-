package phone

import "testing"

func TestNormalizeSameSubscriber(t *testing.T) {
	a, err := Normalize("8 (900) 123-45-67")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Normalize("+7 900 123 45 67")
	if err != nil {
		t.Fatal(err)
	}
	if a != b || a != "9001234567" {
		t.Fatalf("got %q and %q", a, b)
	}
	if Display(a) != "+7 (900) 123-45-67" {
		t.Fatal(Display(a))
	}
}

func TestNormalizeRejectsShort(t *testing.T) {
	if _, err := Normalize("12345"); err == nil {
		t.Fatal("expected error")
	}
}
