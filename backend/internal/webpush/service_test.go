package webpush

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type fakeStore struct {
	settings map[string][]byte
	subs     []PushSubscription
	deleted  []string
	touched  []string
}

func (f *fakeStore) GetSystemSetting(_ context.Context, key string) ([]byte, error) {
	return f.settings[key], nil
}

func (f *fakeStore) UpsertSystemSetting(_ context.Context, key string, value []byte) error {
	if f.settings == nil {
		f.settings = map[string][]byte{}
	}
	f.settings[key] = value
	return nil
}

func (f *fakeStore) ListSubscriptionsByUser(_ context.Context, userID string) ([]PushSubscription, error) {
	out := make([]PushSubscription, 0)
	for _, s := range f.subs {
		if s.UserID == userID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeStore) DeleteSubscriptionByEndpoint(_ context.Context, endpoint string) error {
	f.deleted = append(f.deleted, endpoint)
	return nil
}

func (f *fakeStore) TouchSubscription(_ context.Context, endpoint string) error {
	f.touched = append(f.touched, endpoint)
	return nil
}

func TestVAPIDKeyGenAndEncryption(t *testing.T) {
	store := &fakeStore{}
	svc, err := NewService(context.Background(), store, "", "", "mailto:test@recomp.cat")
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	if svc.PublicKey() == "" {
		t.Fatalf("expected non-empty public key")
	}
	if len(store.settings["vapid_keys"]) == 0 {
		t.Fatalf("expected generated vapid_keys saved in system_settings")
	}

	// Reloading from system_settings should reuse exact same public key.
	svc2, err := NewService(context.Background(), store, "", "", "")
	if err != nil {
		t.Fatalf("NewService reload failed: %v", err)
	}
	if svc2.PublicKey() != svc.PublicKey() {
		t.Fatalf("expected persisted VAPID public key reuse: got %s vs %s", svc2.PublicKey(), svc.PublicKey())
	}

	authHeader, err := svc.buildVAPIDAuthHeader("https://fcm.googleapis.com/fcm/send/abc123")
	if err != nil {
		t.Fatalf("buildVAPIDAuthHeader failed: %v", err)
	}
	if !strings.HasPrefix(authHeader, "vapid t=") || !strings.Contains(authHeader, ", k="+svc.PublicKey()) {
		t.Fatalf("unexpected VAPID auth header: %s", authHeader)
	}

	// Generate subscriber P-256 keypair and 16-byte auth secret.
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("P256 GenerateKey failed: %v", err)
	}
	uaPubB64 := base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes())
	authSecret := make([]byte, 16)
	_, _ = rand.Read(authSecret)
	authB64 := base64.RawURLEncoding.EncodeToString(authSecret)

	encrypted, err := encryptPayload(uaPubB64, authB64, []byte(`{"title":"Recomp","body":"Hola"}`))
	if err != nil {
		t.Fatalf("encryptPayload failed: %v", err)
	}
	// RFC 8188 header = 16 (salt) + 4 (rs) + 1 (idlen=65) + 65 (asPub) = 86 bytes, plus ciphertext + 16-byte GCM tag.
	if len(encrypted) <= 86+16 {
		t.Fatalf("encrypted payload too short: %d bytes", len(encrypted))
	}
	if rs := binary.BigEndian.Uint32(encrypted[16:20]); rs != 4096 {
		t.Fatalf("unexpected record size: %d", rs)
	}
	if encrypted[20] != 65 || encrypted[21] != 0x04 {
		t.Fatalf("unexpected idlen or uncompressed point prefix: %d / 0x%02x", encrypted[20], encrypted[21])
	}
}

func TestSendToUserHandles201And410Gone(t *testing.T) {
	uaPriv, _ := ecdh.P256().GenerateKey(rand.Reader)
	uaPubB64 := base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes())
	authB64 := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef"))

	store := &fakeStore{
		subs: []PushSubscription{
			{ID: 1, UserID: "u1", Endpoint: "https://push.test/ok", P256dh: uaPubB64, AuthSecret: authB64},
			{ID: 2, UserID: "u1", Endpoint: "https://push.test/expired", P256dh: uaPubB64, AuthSecret: authB64},
		},
	}

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Content-Encoding") != "aes128gcm" {
				t.Fatalf("missing aes128gcm header")
			}
			if !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
				t.Fatalf("missing VAPID authorization header")
			}
			if strings.HasSuffix(r.URL.Path, "/expired") {
				return &http.Response{StatusCode: http.StatusGone, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(""))}, nil
		}),
	}

	pub, priv, _ := GenerateVAPIDKeys()
	svc, err := NewServiceWithHTTPClient(context.Background(), store, pub, priv, "mailto:test@recomp.cat", httpClient)
	if err != nil {
		t.Fatalf("NewServiceWithHTTPClient failed: %v", err)
	}

	sent, failed, err := svc.SendTestToUser(context.Background(), "u1")
	if err != nil {
		t.Fatalf("expected partial success without error, got %v", err)
	}
	if sent != 1 || failed != 1 {
		t.Fatalf("got sent=%d failed=%d, want 1/1", sent, failed)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "https://push.test/expired" {
		t.Fatalf("expected expired endpoint deleted, got %v", store.deleted)
	}
	if len(store.touched) != 1 || store.touched[0] != "https://push.test/ok" {
		t.Fatalf("expected active endpoint touched, got %v", store.touched)
	}
}
