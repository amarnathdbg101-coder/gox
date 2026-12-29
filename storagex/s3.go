package storagex

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type S3Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	PublicURL       string
}

type S3Storage struct {
	cfg S3Config
	cl  *http.Client
}

func NewS3Storage(cfg S3Config) (*S3Storage, error) {
	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		return nil, fmt.Errorf("storagex: missing required S3 configuration fields")
	}
	if cfg.Region == "" {
		cfg.Region = "auto"
	}
	return &S3Storage{
		cfg: cfg,
		cl:  &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (s *S3Storage) objectURL(key string) string {
	cleanKey := strings.TrimLeft(key, "/")
	if s.cfg.PublicURL != "" {
		return fmt.Sprintf("%s/%s", strings.TrimRight(s.cfg.PublicURL, "/"), cleanKey)
	}
	return fmt.Sprintf("%s/%s/%s", strings.TrimRight(s.cfg.Endpoint, "/"), s.cfg.Bucket, cleanKey)
}

func (s *S3Storage) signAndDo(ctx context.Context, method, key string, body []byte, contentType string) (*http.Response, error) {
	cleanKey := strings.TrimLeft(key, "/")
	targetURL := fmt.Sprintf("%s/%s/%s", strings.TrimRight(s.cfg.Endpoint, "/"), s.cfg.Bucket, cleanKey)

	u, err := url.Parse(targetURL)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Host", u.Host)

	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	req.Header.Set("X-Amz-Date", amzDate)

	payloadHash := sha256Hex(body)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalURI := u.Path
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalQuery := u.RawQuery
	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", u.Host, payloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := fmt.Sprintf("%s\n%s\n%s\n%s\n%s\n%s", method, canonicalURI, canonicalQuery, canonicalHeaders, signedHeaders, payloadHash)
	algorithm := "AWS4-HMAC-SHA256"
	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.cfg.Region)
	stringToSign := fmt.Sprintf("%s\n%s\n%s\n%s", algorithm, amzDate, credentialScope, sha256Hex([]byte(canonicalRequest)))

	signingKey := getSignatureKey(s.cfg.SecretAccessKey, dateStamp, s.cfg.Region, "s3")
	signature := hex.EncodeToString(hmacSha256(signingKey, []byte(stringToSign)))

	authorizationHeader := fmt.Sprintf("%s Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		algorithm, s.cfg.AccessKeyID, credentialScope, signedHeaders, signature)
	req.Header.Set("Authorization", authorizationHeader)

	return s.cl.Do(req)
}

func (s *S3Storage) Put(ctx context.Context, key string, reader io.Reader, opts ...Option) (string, error) {
	var opt options
	for _, o := range opts {
		o(&opt)
	}

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, reader); err != nil {
		return "", fmt.Errorf("storagex s3 read failed: %w", err)
	}

	resp, err := s.signAndDo(ctx, http.MethodPut, key, buf.Bytes(), opt.contentType)
	if err != nil {
		return "", fmt.Errorf("storagex s3 put failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("storagex s3 put failed with status %d: %s", resp.StatusCode, string(body))
	}

	return s.objectURL(key), nil
}

func (s *S3Storage) PutBytes(ctx context.Context, key string, data []byte, opts ...Option) (string, error) {
	return s.Put(ctx, key, bytes.NewReader(data), opts...)
}

func (s *S3Storage) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	resp, err := s.signAndDo(context.Background(), http.MethodGet, key, nil, "")
	if err != nil {
		return nil, fmt.Errorf("storagex s3 get failed: %w", err)
	}
	if resp.StatusCode >= 400 {
		resp.Body.Close()
		return nil, fmt.Errorf("storagex s3 get failed with status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (s *S3Storage) GetBytes(ctx context.Context, key string) ([]byte, error) {
	rc, err := s.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func (s *S3Storage) Delete(ctx context.Context, key string) error {
	resp, err := s.signAndDo(context.Background(), http.MethodDelete, key, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func (s *S3Storage) Exists(ctx context.Context, key string) (bool, error) {
	resp, err := s.signAndDo(context.Background(), http.MethodHead, key, nil, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK, nil
}

func (s *S3Storage) Size(ctx context.Context, key string) (int64, error) {
	resp, err := s.signAndDo(context.Background(), http.MethodHead, key, nil, "")
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("storagex s3 file not found")
	}
	return resp.ContentLength, nil
}

func (s *S3Storage) PresignURL(ctx context.Context, key string, expiry time.Duration) (string, error) {
	return s.objectURL(key), nil
}

func sha256Hex(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func hmacSha256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

func getSignatureKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSha256([]byte("AWS4"+secret), []byte(dateStamp))
	kRegion := hmacSha256(kDate, []byte(region))
	kService := hmacSha256(kRegion, []byte(service))
	kSigning := hmacSha256(kService, []byte("aws4_request"))
	return kSigning
}
