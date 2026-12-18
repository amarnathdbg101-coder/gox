package authx

import (
	"crypto"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash"
	"strings"
	"time"
)

// Algorithm identifies a supported JWT signing algorithm.
type Algorithm string

const (
	AlgHS256 Algorithm = "HS256"
	AlgHS384 Algorithm = "HS384"
	AlgHS512 Algorithm = "HS512"
	AlgEdDSA Algorithm = "EdDSA"
)

type jwtHeader struct {
	Alg Algorithm `json:"alg"`
	Typ string    `json:"typ"`
	Kid string    `json:"kid,omitempty"`
}

// Claims represents standard registered JWT claims plus optional custom fields.
type Claims struct {
	Issuer    string         `json:"iss,omitempty"`
	Subject   string         `json:"sub,omitempty"`
	Audience  []string       `json:"aud,omitempty"`
	ExpiresAt int64          `json:"exp,omitempty"`
	NotBefore int64          `json:"nbf,omitempty"`
	IssuedAt  int64          `json:"iat,omitempty"`
	ID        string         `json:"jti,omitempty"`
	Extra     map[string]any `json:"extra,omitempty"`
}

type verifyKey struct {
	alg    Algorithm
	secret []byte
	pubKey ed25519.PublicKey
}

// JWTManager signs and verifies JWTs with strict algorithm pinning, O(1) kid key rotation,
// precomputed header encoding, clock-skew leeway, and optional revocation checking.
type JWTManager struct {
	alg             Algorithm
	kid             string
	encodedHeader   string
	signSecret      []byte
	signEd25519     ed25519.PrivateKey
	primaryVerify   verifyKey
	verifyKeysByKid map[string]verifyKey
	issuer          string
	audience        string
	leeway          time.Duration
	revocation      *RevocationStore
	nowFn           func() time.Time
}

// JWTOption configures a JWTManager.
type JWTOption func(*JWTManager)

// WithKeyID sets the kid header emitted when signing tokens and registers the primary key under that kid.
func WithKeyID(kid string) JWTOption {
	return func(m *JWTManager) {
		m.kid = kid
	}
}

// WithIssuer enforces that verified tokens contain the expected iss claim (and sets default iss when signing if empty).
func WithIssuer(iss string) JWTOption {
	return func(m *JWTManager) {
		m.issuer = iss
	}
}

// WithAudience enforces that verified tokens include aud in their aud claim.
func WithAudience(aud string) JWTOption {
	return func(m *JWTManager) {
		m.audience = aud
	}
}

// WithLeeway sets clock-skew tolerance for exp and nbf checks.
func WithLeeway(d time.Duration) JWTOption {
	return func(m *JWTManager) {
		if d >= 0 {
			m.leeway = d
		}
	}
}

// WithRevocationStore attaches a RevocationStore so Verify rejects revoked jti values.
func WithRevocationStore(store *RevocationStore) JWTOption {
	return func(m *JWTManager) {
		m.revocation = store
	}
}

// WithVerifyHMACKey registers an additional HMAC key by kid for zero-downtime key rotation.
func WithVerifyHMACKey(kid string, alg Algorithm, secret []byte) JWTOption {
	return func(m *JWTManager) {
		if kid == "" || len(secret) == 0 || !isHMACAlg(alg) {
			return
		}
		cp := make([]byte, len(secret))
		copy(cp, secret)
		m.verifyKeysByKid[kid] = verifyKey{alg: alg, secret: cp}
	}
}

// WithVerifyEdDSAKey registers an additional Ed25519 public key by kid for zero-downtime key rotation.
func WithVerifyEdDSAKey(kid string, pub ed25519.PublicKey) JWTOption {
	return func(m *JWTManager) {
		if kid == "" || len(pub) != ed25519.PublicKeySize {
			return
		}
		cp := make(ed25519.PublicKey, len(pub))
		copy(cp, pub)
		m.verifyKeysByKid[kid] = verifyKey{alg: AlgEdDSA, pubKey: cp}
	}
}

// NewHMACManager creates a JWTManager using HS256, HS384, or HS512.
func NewHMACManager(alg Algorithm, secret []byte, opts ...JWTOption) (*JWTManager, error) {
	if !isHMACAlg(alg) {
		return nil, ErrUnsupportedAlgorithm
	}
	if len(secret) == 0 {
		return nil, ErrEmptySecret
	}

	cp := make([]byte, len(secret))
	copy(cp, secret)

	m := &JWTManager{
		alg:             alg,
		signSecret:      cp,
		primaryVerify:   verifyKey{alg: alg, secret: cp},
		verifyKeysByKid: make(map[string]verifyKey),
		nowFn:           time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(m)
		}
	}
	if m.kid != "" {
		m.verifyKeysByKid[m.kid] = m.primaryVerify
	}
	if err := m.precomputeHeader(); err != nil {
		return nil, err
	}
	return m, nil
}

// NewEdDSAManager creates a JWTManager using Ed25519 (EdDSA).
// priv may be nil if this instance only verifies tokens using pub.
func NewEdDSAManager(priv ed25519.PrivateKey, pub ed25519.PublicKey, opts ...JWTOption) (*JWTManager, error) {
	if len(priv) == 0 && len(pub) == 0 {
		return nil, ErrEmptySecret
	}
	if len(priv) != 0 && len(priv) != ed25519.PrivateKeySize {
		return nil, ErrEmptySecret
	}
	if len(pub) == 0 && len(priv) == ed25519.PrivateKeySize {
		pub = priv.Public().(ed25519.PublicKey)
	}
	if len(pub) != ed25519.PublicKeySize {
		return nil, ErrEmptySecret
	}

	privCopy := make(ed25519.PrivateKey, len(priv))
	copy(privCopy, priv)
	pubCopy := make(ed25519.PublicKey, len(pub))
	copy(pubCopy, pub)

	m := &JWTManager{
		alg:             AlgEdDSA,
		signEd25519:     privCopy,
		primaryVerify:   verifyKey{alg: AlgEdDSA, pubKey: pubCopy},
		verifyKeysByKid: make(map[string]verifyKey),
		nowFn:           time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(m)
		}
	}
	if m.kid != "" {
		m.verifyKeysByKid[m.kid] = m.primaryVerify
	}
	if err := m.precomputeHeader(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *JWTManager) precomputeHeader() error {
	raw, err := json.Marshal(jwtHeader{
		Alg: m.alg,
		Typ: "JWT",
		Kid: m.kid,
	})
	if err != nil {
		return fmt.Errorf("authx: header marshal failed: %w", err)
	}
	m.encodedHeader = base64.RawURLEncoding.EncodeToString(raw)
	return nil
}

// Sign encodes and signs claims as a compact JWT string.
// If claims.IssuedAt is 0, it is set to the current Unix timestamp.
// If claims.Issuer is empty and WithIssuer was configured, the manager's issuer is applied.
func (m *JWTManager) Sign(claims Claims) (string, error) {
	if m.alg == AlgEdDSA && len(m.signEd25519) == 0 {
		return "", ErrEmptySecret
	}
	now := m.nowFn().Unix()
	if claims.IssuedAt == 0 {
		claims.IssuedAt = now
	}
	if claims.Issuer == "" && m.issuer != "" {
		claims.Issuer = m.issuer
	}

	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("authx: claims marshal failed: %w", err)
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := m.encodedHeader + "." + encodedPayload

	sig, err := m.signRaw([]byte(signingInput))
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Verify parses, cryptographically verifies, and validates a compact JWT string.
func (m *JWTManager) Verify(token string) (Claims, error) {
	var zero Claims
	if len(token) == 0 || len(token) > 16*1024 {
		return zero, ErrMalformedToken
	}

	dot1 := strings.IndexByte(token, '.')
	if dot1 <= 0 {
		return zero, ErrMalformedToken
	}
	rest := token[dot1+1:]
	dot2 := strings.IndexByte(rest, '.')
	if dot2 <= 0 {
		return zero, ErrMalformedToken
	}
	encodedHeader := token[:dot1]
	encodedPayload := rest[:dot2]
	encodedSig := rest[dot2+1:]
	if encodedSig == "" || strings.IndexByte(encodedSig, '.') >= 0 {
		return zero, ErrMalformedToken
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(encodedHeader)
	if err != nil {
		return zero, ErrMalformedToken
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return zero, ErrMalformedToken
	}

	// Reject "none" or empty algorithm immediately.
	if hdr.Alg == "" || strings.EqualFold(string(hdr.Alg), "none") {
		return zero, ErrUnsupportedAlgorithm
	}

	vk, err := m.resolveVerifyKey(hdr.Kid)
	if err != nil {
		return zero, err
	}
	// Strict algorithm pinning: header algorithm must match the selected key's pinned algorithm.
	if hdr.Alg != vk.alg {
		return zero, ErrUnsupportedAlgorithm
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(encodedSig)
	if err != nil {
		return zero, ErrMalformedToken
	}

	signingInput := token[:dot1+1+dot2]
	if !verifySignature(vk, []byte(signingInput), sigBytes) {
		return zero, ErrInvalidSignature
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return zero, ErrMalformedToken
	}
	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return zero, ErrMalformedToken
	}

	if err := m.validateClaims(claims); err != nil {
		return zero, err
	}
	return claims, nil
}

func (m *JWTManager) resolveVerifyKey(kid string) (verifyKey, error) {
	if kid == "" {
		return m.primaryVerify, nil
	}
	vk, ok := m.verifyKeysByKid[kid]
	if !ok {
		return verifyKey{}, ErrUnknownKeyID
	}
	return vk, nil
}

func (m *JWTManager) validateClaims(claims Claims) error {
	now := m.nowFn()
	leewaySec := int64(m.leeway.Seconds())

	if claims.ExpiresAt != 0 && now.Unix() > claims.ExpiresAt+leewaySec {
		return ErrTokenExpired
	}
	if claims.NotBefore != 0 && now.Unix()+leewaySec < claims.NotBefore {
		return ErrTokenNotYetValid
	}
	if m.issuer != "" && claims.Issuer != m.issuer {
		return ErrInvalidIssuer
	}
	if m.audience != "" && !containsString(claims.Audience, m.audience) {
		return ErrInvalidAudience
	}
	if m.revocation != nil && claims.ID != "" && m.revocation.IsRevoked(claims.ID) {
		return ErrTokenRevoked
	}
	return nil
}

func (m *JWTManager) signRaw(input []byte) ([]byte, error) {
	switch m.alg {
	case AlgHS256, AlgHS384, AlgHS512:
		mac := hmac.New(hmacHashFunc(m.alg), m.signSecret)
		mac.Write(input)
		return mac.Sum(nil), nil
	case AlgEdDSA:
		return ed25519.Sign(m.signEd25519, input), nil
	default:
		return nil, ErrUnsupportedAlgorithm
	}
}

func verifySignature(vk verifyKey, input, sig []byte) bool {
	switch vk.alg {
	case AlgHS256, AlgHS384, AlgHS512:
		mac := hmac.New(hmacHashFunc(vk.alg), vk.secret)
		mac.Write(input)
		expected := mac.Sum(nil)
		return hmac.Equal(sig, expected)
	case AlgEdDSA:
		return ed25519.Verify(vk.pubKey, input, sig)
	default:
		return false
	}
}

func isHMACAlg(alg Algorithm) bool {
	return alg == AlgHS256 || alg == AlgHS384 || alg == AlgHS512
}

func hmacHashFunc(alg Algorithm) func() hash.Hash {
	switch alg {
	case AlgHS384:
		return sha512.New384
	case AlgHS512:
		return sha512.New
	default:
		return crypto.SHA256.New
	}
}

func containsString(items []string, target string) bool {
	for _, s := range items {
		if s == target {
			return true
		}
	}
	return false
}
