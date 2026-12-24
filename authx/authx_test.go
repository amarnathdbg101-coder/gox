package authx

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestJWTHMACSignVerifyAndClaims(t *testing.T) {
	secret := []byte("super-secret-32-byte-signing-key!")
	mgr, err := NewHMACManager(
		AlgHS256,
		secret,
		WithKeyID("v1"),
		WithIssuer("studysilo.in"),
		WithAudience("web"),
		WithLeeway(5*time.Second),
	)
	if err != nil {
		t.Fatalf("NewHMACManager() error = %v", err)
	}

	token, err := mgr.Sign(Claims{
		Subject:   "user-123",
		Audience:  []string{"web", "mobile"},
		ExpiresAt: time.Now().Add(15 * time.Minute).Unix(),
		ID:        "jti-1",
		Extra:     map[string]any{"role": "student"},
	})
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	claims, err := mgr.Verify(token)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if claims.Subject != "user-123" || claims.Issuer != "studysilo.in" || claims.Extra["role"] != "student" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestJWTEdDSASignVerifyAndKeyRotation(t *testing.T) {
	pubOld, privOld, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey(old) = %v", err)
	}
	pubNew, privNew, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey(new) = %v", err)
	}

	oldSigner, err := NewEdDSAManager(privOld, pubOld, WithKeyID("k1"))
	if err != nil {
		t.Fatalf("oldSigner = %v", err)
	}
	oldToken, err := oldSigner.Sign(Claims{
		Subject:   "u1",
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("oldSigner.Sign = %v", err)
	}

	// New verifier signs with k2, but still accepts k1 during rotation window.
	rotatedVerifier, err := NewEdDSAManager(privNew, pubNew, WithKeyID("k2"), WithVerifyEdDSAKey("k1", pubOld))
	if err != nil {
		t.Fatalf("rotatedVerifier = %v", err)
	}
	claims, err := rotatedVerifier.Verify(oldToken)
	if err != nil || claims.Subject != "u1" {
		t.Fatalf("rotatedVerifier.Verify(oldToken) = %+v, err=%v", claims, err)
	}
}

func TestJWTECDSASignVerifyAndKeyRotation(t *testing.T) {
	privKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey(P256) = %v", err)
	}

	mgr, err := NewECDSAManager(AlgES256, privKey, &privKey.PublicKey, WithKeyID("es256-v1"))
	if err != nil {
		t.Fatalf("NewECDSAManager = %v", err)
	}

	token, err := mgr.Sign(Claims{
		Subject:   "ecdsa-user",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("mgr.Sign() = %v", err)
	}

	claims, err := mgr.Verify(token)
	if err != nil || claims.Subject != "ecdsa-user" {
		t.Fatalf("mgr.Verify() = %+v, err=%v", claims, err)
	}
}

func TestJWTAudienceStringOrArrayParsing(t *testing.T) {
	secret := []byte("secret-key-123")
	mgr, _ := NewHMACManager(AlgHS256, secret, WithAudience("my-api"))

	// Token with single string audience: {"aud": "my-api"}
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadSingle := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"u1","aud":"my-api"}`))
	sigInputSingle := hdr + "." + payloadSingle
	sigSingle, _ := mgr.signRaw([]byte(sigInputSingle))
	tokSingle := sigInputSingle + "." + base64.RawURLEncoding.EncodeToString(sigSingle)

	claimsSingle, err := mgr.Verify(tokSingle)
	if err != nil || len(claimsSingle.Audience) != 1 || claimsSingle.Audience[0] != "my-api" {
		t.Fatalf("failed to parse single string audience: claims=%+v err=%v", claimsSingle, err)
	}

	// Token with array audience: {"aud": ["my-api", "web"]}
	payloadArray := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"u1","aud":["my-api","web"]}`))
	sigInputArray := hdr + "." + payloadArray
	sigArray, _ := mgr.signRaw([]byte(sigInputArray))
	tokArray := sigInputArray + "." + base64.RawURLEncoding.EncodeToString(sigArray)

	claimsArray, err := mgr.Verify(tokArray)
	if err != nil || len(claimsArray.Audience) != 2 || claimsArray.Audience[0] != "my-api" {
		t.Fatalf("failed to parse array audience: claims=%+v err=%v", claimsArray, err)
	}
}

func TestBearerTokenAndShorthands(t *testing.T) {
	secret := []byte("super-secret")
	tok, err := SignToken(secret, Claims{Subject: "bearer-user", ExpiresAt: time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatalf("SignToken failed: %v", err)
	}

	claims, err := VerifyToken(secret, tok)
	if err != nil || claims.Subject != "bearer-user" {
		t.Fatalf("VerifyToken failed: claims=%+v err=%v", claims, err)
	}

	bearerHeader := "Bearer " + tok
	extracted, err := ExtractBearerToken(bearerHeader)
	if err != nil || extracted != tok {
		t.Fatalf("ExtractBearerToken failed: got=%q err=%v", extracted, err)
	}

	mgr, _ := NewHMACManager(AlgHS256, secret)
	bearerClaims, err := mgr.VerifyBearer(bearerHeader)
	if err != nil || bearerClaims.Subject != "bearer-user" {
		t.Fatalf("VerifyBearer failed: claims=%+v err=%v", bearerClaims, err)
	}

	if _, err := ExtractBearerToken("InvalidHeader"); err != ErrInvalidBearerToken {
		t.Fatalf("expected ErrInvalidBearerToken for invalid header, got %v", err)
	}
}

func TestJWTSecurityRejections(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	store := NewRevocationStore(WithRevocationSweepInterval(0))
	defer store.Close()

	mgr, err := NewHMACManager(
		AlgHS256,
		secret,
		WithKeyID("v1"),
		WithIssuer("auth.local"),
		WithAudience("api"),
		WithRevocationStore(store),
	)
	if err != nil {
		t.Fatalf("NewHMACManager = %v", err)
	}

	// 1. alg=none bypass attempt
	noneHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"admin"}`))
	if _, err := mgr.Verify(noneHeader + "." + payload + ".sig"); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Fatalf("expected ErrUnsupportedAlgorithm for alg=none, got %v", err)
	}

	// 2. Algorithm confusion (HS512 header against HS256 pinned key)
	hs512Header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS512","typ":"JWT","kid":"v1"}`))
	if _, err := mgr.Verify(hs512Header + "." + payload + ".sig"); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Fatalf("expected ErrUnsupportedAlgorithm for alg mismatch, got %v", err)
	}

	// 3. Unknown kid
	unknownKidHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT","kid":"v999"}`))
	if _, err := mgr.Verify(unknownKidHeader + "." + payload + ".sig"); !errors.Is(err, ErrUnknownKeyID) {
		t.Fatalf("expected ErrUnknownKeyID, got %v", err)
	}

	// 4. Expired token
	expTok, _ := mgr.Sign(Claims{
		Subject:   "u1",
		Audience:  []string{"api"},
		ExpiresAt: time.Now().Add(-10 * time.Second).Unix(),
	})
	if _, err := mgr.Verify(expTok); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("expected ErrTokenExpired, got %v", err)
	}

	// 5. Revoked token
	revTok, _ := mgr.Sign(Claims{
		Subject:   "u1",
		Audience:  []string{"api"},
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
		ID:        "jti-revoked",
	})
	store.Revoke("jti-revoked", time.Now().Add(time.Minute))
	if _, err := mgr.Verify(revTok); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("expected ErrTokenRevoked, got %v", err)
	}

	// 6. Tampered signature
	validTok, _ := mgr.Sign(Claims{
		Subject:   "u1",
		Audience:  []string{"api"},
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	parts := strings.Split(validTok, ".")
	tampered := parts[0] + "." + parts[1] + ".tampered_sig"
	if _, err := mgr.Verify(tampered); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}
}

func TestRevocationStoreConcurrencyAndExpiry(t *testing.T) {
	store := NewRevocationStore(
		WithRevocationMaxEntries(128),
		WithRevocationSweepInterval(25*time.Millisecond),
	)
	defer store.Close()

	store.Revoke("short-lived", time.Now().Add(30*time.Millisecond))
	if !store.IsRevoked("short-lived") {
		t.Fatalf("expected short-lived to be revoked")
	}
	time.Sleep(60 * time.Millisecond)
	if store.IsRevoked("short-lived") {
		t.Fatalf("expected short-lived to expire")
	}

	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				jti := fmt.Sprintf("jti-%d-%d", id, i)
				store.Revoke(jti, time.Now().Add(time.Minute))
				_ = store.IsRevoked(jti)
			}
		}(g)
	}
	wg.Wait()
}

func TestPasswordHashVerifyAndRehash(t *testing.T) {
	hash, err := HashPassword("CorrectHorseBatteryStaple!", WithPasswordIterations(10000), WithPasswordSaltBytes(32), WithPasswordHashBytes(64))
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if !strings.HasPrefix(hash, "$pbkdf2-sha256$i=10000$") {
		t.Fatalf("unexpected PHC format: %s", hash)
	}
	if err := VerifyPassword("CorrectHorseBatteryStaple!", hash); err != nil {
		t.Fatalf("VerifyPassword(valid) error = %v", err)
	}
	if err := VerifyPassword("wrong-password", hash); !errors.Is(err, ErrPasswordMismatch) {
		t.Fatalf("expected ErrPasswordMismatch, got %v", err)
	}
	if !NeedsRehash(hash, 50000) {
		t.Fatalf("expected NeedsRehash=true when target > current")
	}
	if NeedsRehash(hash, 10000) {
		t.Fatalf("expected NeedsRehash=false when target == current")
	}
}

func TestOTPAPIKeyAndPKCE(t *testing.T) {
	otp, err := GenerateOTP(6)
	if err != nil || len(otp) != 6 {
		t.Fatalf("GenerateOTP(6) = %q, err=%v", otp, err)
	}
	for i := 0; i < len(otp); i++ {
		if otp[i] < '0' || otp[i] > '9' {
			t.Fatalf("non-digit in OTP: %q", otp)
		}
	}

	rawKey, keyHash, err := GenerateAPIKey("sk_live_", 24)
	if err != nil || !strings.HasPrefix(rawKey, "sk_live_") || len(keyHash) != 64 {
		t.Fatalf("GenerateAPIKey failed: raw=%q hash=%q err=%v", rawKey, keyHash, err)
	}
	if !ConstantTimeEqual(HashToken(rawKey), keyHash) {
		t.Fatalf("HashToken(rawKey) did not match keyHash")
	}

	verifier, challenge, err := GeneratePKCE()
	if err != nil {
		t.Fatalf("GeneratePKCE = %v", err)
	}
	if !VerifyPKCE(verifier, challenge) {
		t.Fatalf("VerifyPKCE(valid) returned false")
	}
	if VerifyPKCE("wrong-verifier", challenge) {
		t.Fatalf("VerifyPKCE(invalid) returned true")
	}
}

func BenchmarkJWTHS256Sign(b *testing.B) {
	mgr, _ := NewHMACManager(AlgHS256, []byte("0123456789abcdef0123456789abcdef"), WithKeyID("v1"))
	claims := Claims{Subject: "user-1", ExpiresAt: time.Now().Add(time.Hour).Unix(), ID: "jti-1"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = mgr.Sign(claims)
	}
}

func BenchmarkJWTHS256Verify(b *testing.B) {
	mgr, _ := NewHMACManager(AlgHS256, []byte("0123456789abcdef0123456789abcdef"), WithKeyID("v1"))
	tok, _ := mgr.Sign(Claims{Subject: "user-1", ExpiresAt: time.Now().Add(time.Hour).Unix(), ID: "jti-1"})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = mgr.Verify(tok)
	}
}
