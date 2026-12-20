package auth

import "testing"

func TestPasswordLength(t *testing.T) {
	if err := ValidatePassword("short"); err != ErrPasswordShort {
		t.Fatal(err)
	}
	long := make([]byte, MaxPasswordBytes+1)
	for i := range long {
		long[i] = 'a'
	}
	if err := ValidatePassword(string(long)); err != ErrPasswordLong {
		t.Fatal(err)
	}
	hash, err := Hash("correct-horse")
	if err != nil {
		t.Fatal(err)
	}
	if !Check(hash, "correct-horse") || Check(hash, "other-horse") {
		t.Fatal("bcrypt check")
	}
	if !IsPlaceholder("change-me") || !IsPlaceholder(" Change-Me-Admin ") {
		t.Fatal("placeholder not recognized")
	}
	if IsPlaceholder("correct-horse") || IsPlaceholder("") {
		t.Fatal("real password marked as placeholder")
	}
}
