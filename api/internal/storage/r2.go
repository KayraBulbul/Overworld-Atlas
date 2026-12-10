// Package storage provides S3-compatible object storage operations for Cloudflare R2.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// ErrNotFound indicates the requested object does not exist in storage.
var ErrNotFound = errors.New("storage object not found")

// PresignedPut describes a browser-executable presigned PUT request.
type PresignedPut struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

// ObjectMeta holds object metadata returned from HeadObject.
type ObjectMeta struct {
	SizeBytes   int64
	ContentType string
}

// Store abstracts Cloudflare R2 / S3 object operations for handlers and tests.
type Store interface {
	Enabled() bool
	PublicURL(objectKey string) string
	PresignPut(ctx context.Context, objectKey, contentType string, sizeBytes int64, cacheControl string, ttl time.Duration) (PresignedPut, error)
	HeadObject(ctx context.Context, objectKey string) (ObjectMeta, error)
	ReadPrefix(ctx context.Context, objectKey string, maxBytes int64) ([]byte, error)
	CopyObject(ctx context.Context, srcKey, dstKey, contentType, cacheControl string) error
	DeleteObject(ctx context.Context, objectKey string) error
}

// R2Config holds connection details for a Cloudflare R2 or S3-compatible bucket.
type R2Config struct {
	Endpoint        string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	PublicBaseURL   string
}

// R2Client implements Store against Cloudflare R2 (or MinIO/S3-compatible endpoints).
type R2Client struct {
	enabled       bool
	bucket        string
	publicBaseURL string
	client        *s3.Client
	presigner     *s3.PresignClient
}

// NewR2Client builds an R2Client. When any credential is empty, the returned
// client reports Enabled() == false while still allowing safe nil-free wiring.
func NewR2Client(cfg R2Config) *R2Client {
	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" || cfg.PublicBaseURL == "" {
		return &R2Client{
			enabled:       false,
			publicBaseURL: strings.TrimRight(cfg.PublicBaseURL, "/"),
		}
	}

	awsCfg := aws.Config{
		Region:      "auto",
		Credentials: credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		// Avoid AWS SDK v2 default CRC32 checksum query parameters that browsers cannot satisfy on presigned R2 PUTs.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}

	s3Client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(strings.TrimRight(cfg.Endpoint, "/"))
		o.UsePathStyle = true
	})

	return &R2Client{
		enabled:       true,
		bucket:        cfg.Bucket,
		publicBaseURL: strings.TrimRight(cfg.PublicBaseURL, "/"),
		client:        s3Client,
		presigner:     s3.NewPresignClient(s3Client),
	}
}

func (c *R2Client) Enabled() bool {
	return c != nil && c.enabled
}

func (c *R2Client) PublicURL(objectKey string) string {
	if c == nil || c.publicBaseURL == "" || strings.TrimSpace(objectKey) == "" {
		return ""
	}
	return c.publicBaseURL + "/" + strings.TrimLeft(objectKey, "/")
}

func (c *R2Client) PresignPut(
	ctx context.Context,
	objectKey, contentType string,
	sizeBytes int64,
	cacheControl string,
	ttl time.Duration,
) (PresignedPut, error) {
	if !c.Enabled() {
		return PresignedPut{}, errors.New("object storage is not configured")
	}

	input := &s3.PutObjectInput{
		Bucket:        aws.String(c.bucket),
		Key:           aws.String(objectKey),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(sizeBytes),
	}
	if cacheControl != "" {
		input.CacheControl = aws.String(cacheControl)
	}

	req, err := c.presigner.PresignPutObject(ctx, input, func(opts *s3.PresignOptions) {
		opts.Expires = ttl
	})
	if err != nil {
		return PresignedPut{}, fmt.Errorf("presign put object: %w", err)
	}

	headers := map[string]string{
		"Content-Type": contentType,
	}
	if cacheControl != "" {
		headers["Cache-Control"] = cacheControl
	}

	return PresignedPut{
		URL:     req.URL,
		Headers: headers,
	}, nil
}

func (c *R2Client) HeadObject(ctx context.Context, objectKey string) (ObjectMeta, error) {
	if !c.Enabled() {
		return ObjectMeta{}, errors.New("object storage is not configured")
	}

	out, err := c.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil {
		if isNotFoundError(err) {
			return ObjectMeta{}, ErrNotFound
		}
		return ObjectMeta{}, fmt.Errorf("head object %q: %w", objectKey, err)
	}

	var size int64
	if out.ContentLength != nil {
		size = *out.ContentLength
	}
	var contentType string
	if out.ContentType != nil {
		contentType = *out.ContentType
	}
	return ObjectMeta{
		SizeBytes:   size,
		ContentType: contentType,
	}, nil
}

func (c *R2Client) ReadPrefix(ctx context.Context, objectKey string, maxBytes int64) ([]byte, error) {
	if !c.Enabled() {
		return nil, errors.New("object storage is not configured")
	}
	if maxBytes <= 0 {
		maxBytes = 512
	}

	rangeHeader := fmt.Sprintf("bytes=0-%d", maxBytes-1)
	out, err := c.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
		Range:  aws.String(rangeHeader),
	})
	if err != nil {
		if isNotFoundError(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("read object prefix %q: %w", objectKey, err)
	}
	defer out.Body.Close()

	data, err := io.ReadAll(io.LimitReader(out.Body, maxBytes))
	if err != nil {
		return nil, fmt.Errorf("read object body %q: %w", objectKey, err)
	}
	return data, nil
}

func (c *R2Client) CopyObject(ctx context.Context, srcKey, dstKey, contentType, cacheControl string) error {
	if !c.Enabled() {
		return errors.New("object storage is not configured")
	}

	rawSource := c.bucket + "/" + strings.TrimLeft(srcKey, "/")
	parts := strings.Split(rawSource, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	copySource := strings.Join(parts, "/")
	input := &s3.CopyObjectInput{
		Bucket:            aws.String(c.bucket),
		CopySource:        aws.String(copySource),
		Key:               aws.String(dstKey),
		ContentType:       aws.String(contentType),
		MetadataDirective: types.MetadataDirectiveReplace,
	}
	if cacheControl != "" {
		input.CacheControl = aws.String(cacheControl)
	}

	if _, err := c.client.CopyObject(ctx, input); err != nil {
		if isNotFoundError(err) {
			return ErrNotFound
		}
		return fmt.Errorf("copy object %q -> %q: %w", srcKey, dstKey, err)
	}
	return nil
}

func (c *R2Client) DeleteObject(ctx context.Context, objectKey string) error {
	if !c.Enabled() || strings.TrimSpace(objectKey) == "" {
		return nil
	}

	_, err := c.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(objectKey),
	})
	if err != nil && !isNotFoundError(err) {
		return fmt.Errorf("delete object %q: %w", objectKey, err)
	}
	return nil
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NotFound", "NoSuchKey", "404":
			return true
		}
	}
	return false
}

// DetectImageMIME verifies image magic bytes for the allowed Phase 7 formats
// (PNG, JPEG, WebP). Returns an empty string for any other payload (including
// SVG, HTML, GIF, or arbitrary binary files).
func DetectImageMIME(prefix []byte) string {
	pngMagic := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if len(prefix) >= len(pngMagic) && bytes.Equal(prefix[:len(pngMagic)], pngMagic) {
		return "image/png"
	}
	if len(prefix) >= 3 && prefix[0] == 0xFF && prefix[1] == 0xD8 && prefix[2] == 0xFF {
		return "image/jpeg"
	}
	if len(prefix) >= 12 && bytes.Equal(prefix[:4], []byte("RIFF")) && bytes.Equal(prefix[8:12], []byte("WEBP")) {
		return "image/webp"
	}
	return ""
}
