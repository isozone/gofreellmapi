package store

import (
	"encoding/hex"
	"strings"
	"testing"
)

func testKey() []byte {
	k, _ := hex.DecodeString("0000000000000000000000000000000000000000000000000000000000000001")
	return k
}

func TestEncryptDecryptRoundTrip(t *testing.T) {
	key := testKey()
	n, ct, err := Encrypt(key, "sk-secret-123")
	if err != nil {
		t.Fatal(err)
	}
	pt, err := Decrypt(key, n, ct)
	if err != nil || pt != "sk-secret-123" {
		t.Fatalf("roundtrip: %q %v", pt, err)
	}
	bad, _ := hex.DecodeString("0000000000000000000000000000000000000000000000000000000000000002")
	if _, err := Decrypt(bad, n, ct); err == nil {
		t.Fatal("expected auth failure with wrong key")
	}
}

func TestStoreRoundtrip(t *testing.T) {
	st, err := Open(":memory:", testKey())
	if err != nil {
		t.Fatal(err)
	}
	tok, _ := st.EnsureUnifiedToken()
	if !strings.HasPrefix(tok, "gofreellmapi-") {
		t.Fatalf("token %q", tok)
	}
	// key encrypt-at-rest roundtrip
	id, err := st.AddKey("agnes", "k1", "sk-agnes-secret", "https://apihub.agnes-ai.cn/v1")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := st.DecryptKey(id)
	if err != nil || plain != "sk-agnes-secret" {
		t.Fatalf("decrypt: %q %v", plain, err)
	}
	ks, _ := st.ListKeys("agnes")
	if len(ks) != 1 || ks[0].BaseURL != "https://apihub.agnes-ai.cn/v1" {
		t.Fatalf("listkeys %+v", ks)
	}
	// model + provider
	_ = st.AddModel("agnes", "agnes-3.0-flash", "Agnes 3.0", 524288, 30, 10, true, true)
	ms, _ := st.ListEnabledModels()
	if len(ms) != 1 || ms[0].ModelID != "agnes-3.0-flash" {
		t.Fatalf("models %+v", ms)
	}
}
