package auth

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"sync"
	"time"
)

// KeyProvider supplies the current RSA public key for JWT verification.
// Implementations can fetch once, refresh periodically, or return a static key.
type KeyProvider interface {
	PublicKey() *rsa.PublicKey
}

// StaticKeyProvider wraps a fixed *rsa.PublicKey. Useful in tests and for
// bootstrapping before a JWKS provider is available.
type StaticKeyProvider struct{ key *rsa.PublicKey }

func NewStaticKeyProvider(key *rsa.PublicKey) StaticKeyProvider {
	return StaticKeyProvider{key: key}
}

func (s StaticKeyProvider) PublicKey() *rsa.PublicKey { return s.key }

// JWKSRetryCount is the number of startup fetch attempts before giving up.
// JWKSRetryDelay is the pause between attempts. Both can be overridden in tests.
var (
	JWKSRetryCount = 5
	JWKSRetryDelay = 3 * time.Second
)

// JWKSKeyProvider fetches the RSA public key from a JWKS endpoint,
// caches it, and refreshes it in the background every hour.
// If account-manager is not yet ready at startup, it retries up to
// JWKSRetryCount times with JWKSRetryDelay between attempts.
type JWKSKeyProvider struct {
	jwksURL string
	mu      sync.RWMutex
	key     *rsa.PublicKey
	stopCh  chan struct{}
}

// NewJWKSKeyProvider creates a provider that fetches the public key from the
// given JWKS URL. Returns an error only if all startup attempts fail.
func NewJWKSKeyProvider(jwksURL string) (*JWKSKeyProvider, error) {
	p := &JWKSKeyProvider{jwksURL: jwksURL, stopCh: make(chan struct{})}

	var lastErr error
	for attempt := 1; attempt <= JWKSRetryCount; attempt++ {
		if attempt > 1 {
			log.Printf("auth: JWKS fetch attempt %d/%d (waiting %s)...", attempt, JWKSRetryCount, JWKSRetryDelay)
			time.Sleep(JWKSRetryDelay)
		}
		if err := p.refresh(); err != nil {
			lastErr = err
			log.Printf("auth: JWKS fetch failed: %v", err)
			continue
		}
		lastErr = nil
		break
	}
	if lastErr != nil {
		return nil, fmt.Errorf("fetch JWKS from %s: %w", jwksURL, lastErr)
	}

	log.Printf("auth: JWKS key loaded from %s", jwksURL)
	go p.refreshLoop()
	return p, nil
}

// PublicKey returns the currently cached RSA public key.
func (p *JWKSKeyProvider) PublicKey() *rsa.PublicKey {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.key
}

// Refresh forces an immediate re-fetch of the JWKS. Useful after a key rotation.
func (p *JWKSKeyProvider) Refresh() error {
	return p.refresh()
}

// Stop halts the background refresh goroutine. Call when the provider is no longer needed.
func (p *JWKSKeyProvider) Stop() { close(p.stopCh) }

func (p *JWKSKeyProvider) refresh() error {
	key, err := fetchFirstRSAKey(p.jwksURL)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.key = key
	p.mu.Unlock()
	return nil
}

func (p *JWKSKeyProvider) refreshLoop() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if err := p.refresh(); err != nil {
				log.Printf("auth: JWKS background refresh failed: %v", err)
			}
		case <-p.stopCh:
			return
		}
	}
}

// jwksResponse is the JSON shape of a JWKS endpoint response.
type jwksResponse struct {
	Keys []jwk `json:"keys"`
}

type jwk struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

var jwksClient = &http.Client{Timeout: 10 * time.Second}

// fetchFirstRSAKey fetches a JWKS URL and returns the first RSA key found.
func fetchFirstRSAKey(jwksURL string) (*rsa.PublicKey, error) {
	resp, err := jwksClient.Get(jwksURL) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", jwksURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JWKS endpoint returned %d", resp.StatusCode)
	}

	var body jwksResponse
	limited := io.LimitReader(resp.Body, 64*1024)
	if err := json.NewDecoder(limited).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode JWKS: %w", err)
	}

	for _, k := range body.Keys {
		if k.Kty != "RSA" {
			continue
		}
		pub, err := jwkToRSA(k)
		if err != nil {
			return nil, fmt.Errorf("parse JWK: %w", err)
		}
		return pub, nil
	}
	return nil, fmt.Errorf("no RSA key found in JWKS response")
}

// jwkToRSA reconstructs an *rsa.PublicKey from base64url-encoded n and e fields.
func jwkToRSA(k jwk) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, fmt.Errorf("decode n: %w", err)
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, fmt.Errorf("decode e: %w", err)
	}
	n := new(big.Int).SetBytes(nBytes)
	e := int(new(big.Int).SetBytes(eBytes).Int64())
	if e == 0 {
		return nil, fmt.Errorf("invalid exponent (0)")
	}
	return &rsa.PublicKey{N: n, E: e}, nil
}
