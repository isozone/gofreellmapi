package store

import (
	"encoding/hex"
	"testing"

	"gofreellmapi/internal/auth"
)

func TestUserPasswordVerify(t *testing.T) {
	k, _ := hex.DecodeString("0000000000000000000000000000000000000000000000000000000000000001")
	st, err := Open(":memory:", k)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword("supersecret123")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddUser("admin@local", hash); err != nil {
		t.Fatal(err)
	}
	id, gotHash, ok, err := st.GetUserByEmail("admin@local")
	if err != nil || !ok || id == 0 {
		t.Fatalf("getuser ok=%v id=%d err=%v", ok, id, err)
	}
	if gotHash != hash {
		t.Fatalf("hash mismatch stored=%q got=%q", hash, gotHash)
	}
	if !auth.VerifyPassword(gotHash, "supersecret123") {
		t.Fatal("correct password should verify")
	}
	if auth.VerifyPassword(gotHash, "wrong") {
		t.Fatal("WRONG password must NOT verify")
	}
}
