package status

import "testing"

func TestCannotSkip(t *testing.T) {
	if err := CanMove(Accepted, Ready, true); err == nil {
		t.Fatal("skip should fail")
	}
	if err := CanMove(Diagnosis, Repair, false); err == nil {
		t.Fatal("repair without price should fail")
	}
	if err := CanMove(Diagnosis, Repair, true); err != nil {
		t.Fatal(err)
	}
	if err := CanMove(Issued, Diagnosis, true); err == nil {
		t.Fatal("issued is final")
	}
	if err := CanMove(Accepted, Cancelled, false); err != nil {
		t.Fatal(err)
	}
	if err := CanMove(Repair, Cancelled, true); err == nil {
		t.Fatal("cancel from repair should fail")
	}
}

func TestReadyLine(t *testing.T) {
	if ReadyLine("") != "Устройство можно забирать." {
		t.Fatal(ReadyLine(""))
	}
	if ReadyLine("ул. Ленина, 12") != "Устройство можно забирать. ул. Ленина, 12" {
		t.Fatal(ReadyLine("ул. Ленина, 12"))
	}
}
