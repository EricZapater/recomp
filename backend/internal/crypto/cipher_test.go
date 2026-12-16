package crypto

import "testing"

func TestCipherRoundtripAndErrors(t *testing.T) {
	c := NewCipher("test-secret-key")

	// Empty string stays empty
	encEmpty, err := c.Encrypt("")
	if err != nil || encEmpty != "" {
		t.Fatalf("expected empty roundtrip, got enc=%q err=%v", encEmpty, err)
	}
	decEmpty, err := c.Decrypt("")
	if err != nil || decEmpty != "" {
		t.Fatalf("expected empty decrypt, got dec=%q err=%v", decEmpty, err)
	}

	secret := "hevy-api-key-123456"
	enc1, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	enc2, err := c.Encrypt(secret)
	if err != nil {
		t.Fatalf("second encrypt failed: %v", err)
	}
	if enc1 == enc2 {
		t.Fatalf("expected distinct ciphertexts due to random nonces")
	}

	dec, err := c.Decrypt(enc1)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if dec != secret {
		t.Fatalf("got %q, want %q", dec, secret)
	}

	// Wrong key fails
	other := NewCipher("different-secret")
	if _, err := other.Decrypt(enc1); err == nil {
		t.Fatalf("expected error decrypting with wrong key")
	}

	// Corrupt payload fails
	if _, err := c.Decrypt("not-valid-base64!!!"); err == nil {
		t.Fatalf("expected error on invalid base64")
	}
	if _, err := c.Decrypt("AAAA"); err == nil {
		t.Fatalf("expected error on short payload")
	}
}
