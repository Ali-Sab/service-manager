package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"service-manager/internal/auth"
)

func TestMain(m *testing.M) {
	// All JWKS tests should fail fast — no waiting between retry attempts.
	auth.JWKSRetryCount = 1
	auth.JWKSRetryDelay = 0
	os.Exit(m.Run())
}

// rsaToJWKS encodes a public key as a minimal JWKS JSON body for testing.
func rsaToJWKS(pub *rsa.PublicKey) []byte {
	n := base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes())
	body, _ := json.Marshal(map[string]interface{}{
		"keys": []map[string]string{
			{"kty": "RSA", "use": "sig", "alg": "RS256", "n": n, "e": e},
		},
	})
	return body
}

func TestFetchPublicKeyFromJWKS(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	want := &priv.PublicKey

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/jwks.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(rsaToJWKS(want))
	}))
	defer srv.Close()

	provider, err := auth.NewJWKSKeyProvider(srv.URL + "/.well-known/jwks.json")
	if err != nil {
		t.Fatalf("NewJWKSKeyProvider: %v", err)
	}
	defer provider.Stop()

	got := provider.PublicKey()
	if got.N.Cmp(want.N) != 0 {
		t.Error("N mismatch: fetched key does not match served key")
	}
	if got.E != want.E {
		t.Errorf("E mismatch: got %d, want %d", got.E, want.E)
	}
}

func TestJWKSProviderRefresh(t *testing.T) {
	priv1, _ := rsa.GenerateKey(rand.Reader, 2048)
	priv2, _ := rsa.GenerateKey(rand.Reader, 2048)

	current := &priv1.PublicKey
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(rsaToJWKS(current))
	}))
	defer srv.Close()

	provider, err := auth.NewJWKSKeyProvider(srv.URL + "/.well-known/jwks.json")
	if err != nil {
		t.Fatalf("NewJWKSKeyProvider: %v", err)
	}
	defer provider.Stop()

	current = &priv2.PublicKey
	if err := provider.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	got := provider.PublicKey()
	if got.N.Cmp(priv2.PublicKey.N) != 0 {
		t.Error("after Refresh, key should reflect new key")
	}
}

func TestJWKSProviderErrorCases(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "server unreachable",
			handler: nil, // no server — use a dead port
		},
		{
			name: "404 response",
			handler: http.NotFound,
		},
		{
			name: "empty keys array",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"keys":[]}`))
			},
		},
		{
			name: "malformed JSON",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`not json`))
			},
		},
		{
			name: "invalid base64 in n field",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"keys":[{"kty":"RSA","n":"!!!invalid!!!","e":"AQAB"}]}`))
			},
		},
		{
			name: "exponent decodes to zero",
			handler: func(w http.ResponseWriter, r *http.Request) {
				// e = base64url of a single zero byte → big.Int = 0
				priv, _ := rsa.GenerateKey(rand.Reader, 2048)
				n := base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes())
				e := base64.RawURLEncoding.EncodeToString([]byte{0})
				body, _ := json.Marshal(map[string]interface{}{
					"keys": []map[string]string{{"kty": "RSA", "n": n, "e": e}},
				})
				w.Header().Set("Content-Type", "application/json")
				w.Write(body)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var jwksURL string
			if tc.handler != nil {
				srv := httptest.NewServer(tc.handler)
				defer srv.Close()
				jwksURL = srv.URL + "/.well-known/jwks.json"
			} else {
				jwksURL = "http://127.0.0.1:19999/.well-known/jwks.json"
			}

			_, err := auth.NewJWKSKeyProvider(jwksURL)
			if err == nil {
				t.Errorf("expected error for case %q, got nil", tc.name)
			}
		})
	}
}

func TestJWKSProviderConcurrentAccessDuringRefresh(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(rsaToJWKS(&priv.PublicKey))
	}))
	defer srv.Close()

	provider, err := auth.NewJWKSKeyProvider(srv.URL + "/.well-known/jwks.json")
	if err != nil {
		t.Fatalf("NewJWKSKeyProvider: %v", err)
	}
	defer provider.Stop()

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			provider.PublicKey()
		}()
		go func() {
			defer wg.Done()
			provider.Refresh() //nolint:errcheck
		}()
	}
	wg.Wait()
}

func TestStaticKeyProvider(t *testing.T) {
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	p := auth.NewStaticKeyProvider(&priv.PublicKey)
	if p.PublicKey() != &priv.PublicKey {
		t.Error("StaticKeyProvider.PublicKey() should return the wrapped key")
	}
}
