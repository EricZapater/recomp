package auth

import "testing"

func TestAccessAndRefreshTokens(t *testing.T) {
	secret := "test-jwt-secret"
	tok, err := GenerateAccessToken(secret, "user-123", "test@recomp.cat", "Test", "master")
	if err != nil {
		t.Fatalf("failed generating access token: %v", err)
	}

	claims, err := ParseAccessToken(secret, tok)
	if err != nil {
		t.Fatalf("failed parsing valid token: %v", err)
	}
	if claims.UserID != "user-123" || claims.Role != "master" || claims.Email != "test@recomp.cat" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := ParseAccessToken("wrong-secret", tok); err == nil {
		t.Fatalf("expected error parsing token with wrong secret")
	}

	raw1, hash1, err := GenerateRefreshToken()
	if err != nil || raw1 == "" || hash1 == "" {
		t.Fatalf("failed generating refresh token: %v", err)
	}
	if HashToken(raw1) != hash1 {
		t.Fatalf("hash mismatch")
	}
	raw2, _, _ := GenerateRefreshToken()
	if raw1 == raw2 {
		t.Fatalf("expected unique refresh tokens")
	}
}
