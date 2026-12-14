package color

import "testing"

func TestParse(t *testing.T) {
	got, err := Parse("#2f6fed")
	if err != nil || got != "#2F6FED" {
		t.Fatal(got, err)
	}
	if _, err := Parse("#FFFFFF"); err == nil {
		t.Fatal("white should fail")
	}
	if _, err := Parse("blue"); err == nil {
		t.Fatal("name should fail")
	}
}
