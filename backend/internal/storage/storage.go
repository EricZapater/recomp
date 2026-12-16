package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"recomp/backend/internal/config"
)

// Storage manages private media objects in Cloudflare R2 with local filesystem fallback.
type Storage struct {
	s3Client      *s3.Client
	presignClient *s3.PresignClient
	bucketName    string
	useR2         bool
	localDir      string
}

// NewStorage initializes a private Cloudflare R2 client when configured, or falls back to local disk.
func NewStorage(cfg *config.Config) *Storage {
	localDir := cfg.UploadDir
	if localDir == "" {
		localDir = filepath.Join(".", "uploads")
	}

	if cfg.R2AccessKeyID == "" || cfg.R2SecretAccessKey == "" || cfg.R2AccountID == "" || cfg.R2BucketName == "" {
		log.Printf("Avís: R2 no configurat completament; s'usarà fallback local a %s.", localDir)
		return &Storage{useR2: false, localDir: localDir}
	}

	endpoint := fmt.Sprintf("https://%s.r2.cloudflarestorage.com", cfg.R2AccountID)
	awsCfg, err := awsconfig.LoadDefaultConfig(
		context.Background(),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.R2AccessKeyID, cfg.R2SecretAccessKey, "")),
		awsconfig.WithRegion("auto"),
	)
	if err != nil {
		log.Printf("Avís: Error carregant configuració R2 (%v); fallback local a %s.", err, localDir)
		return &Storage{useR2: false, localDir: localDir}
	}

	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
	})

	log.Printf("Cloudflare R2 privat activat (bucket: %s).", cfg.R2BucketName)
	return &Storage{
		s3Client:      client,
		presignClient: s3.NewPresignClient(client),
		bucketName:    cfg.R2BucketName,
		useR2:         true,
		localDir:      localDir,
	}
}

// UseR2 reports whether Cloudflare R2 is active.
func (s *Storage) UseR2() bool {
	return s.useR2
}

func sanitizeKey(key string) (string, error) {
	cleaned := path.Clean("/" + strings.TrimSpace(key))
	cleaned = strings.TrimPrefix(cleaned, "/")
	if cleaned == "" || cleaned == "." || strings.Contains(cleaned, "..") {
		return "", fmt.Errorf("clau d'objecte no vàlida")
	}
	return cleaned, nil
}

// PutBytes stores data under key in R2 or local uploads directory.
func (s *Storage) PutBytes(ctx context.Context, key string, data []byte, contentType string) error {
	cleanKey, err := sanitizeKey(key)
	if err != nil {
		return err
	}
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}

	if s.useR2 && s.s3Client != nil {
		_, err := s.s3Client.PutObject(ctx, &s3.PutObjectInput{
			Bucket:      aws.String(s.bucketName),
			Key:         aws.String(cleanKey),
			Body:        bytes.NewReader(data),
			ContentType: aws.String(contentType),
		})
		if err != nil {
			return fmt.Errorf("error pujant objecte a R2: %w", err)
		}
		return nil
	}

	target := filepath.Join(s.localDir, filepath.FromSlash(cleanKey))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("error creant directori local: %w", err)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return fmt.Errorf("error desant fitxer local: %w", err)
	}
	return nil
}

// PresignGet returns a temporary presigned R2 URL or a local authenticated media path.
func (s *Storage) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	cleanKey, err := sanitizeKey(key)
	if err != nil {
		return "", err
	}

	if s.useR2 && s.presignClient != nil {
		if ttl <= 0 {
			ttl = 30 * time.Minute
		}
		out, err := s.presignClient.PresignGetObject(ctx, &s3.GetObjectInput{
			Bucket: aws.String(s.bucketName),
			Key:    aws.String(cleanKey),
		}, s3.WithPresignExpires(ttl))
		if err != nil {
			return "", fmt.Errorf("error generant URL presignada R2: %w", err)
		}
		return out.URL, nil
	}

	parts := strings.Split(cleanKey, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return "/api/media/" + strings.Join(parts, "/"), nil
}

// GetBytes retrieves object bytes and content-type from R2 or local storage.
func (s *Storage) GetBytes(ctx context.Context, key string) ([]byte, string, error) {
	cleanKey, err := sanitizeKey(key)
	if err != nil {
		return nil, "", err
	}

	if s.useR2 && s.s3Client != nil {
		out, err := s.s3Client.GetObject(ctx, &s3.GetObjectInput{
			Bucket: aws.String(s.bucketName),
			Key:    aws.String(cleanKey),
		})
		if err != nil {
			return nil, "", err
		}
		defer out.Body.Close()

		data, err := io.ReadAll(out.Body)
		if err != nil {
			return nil, "", err
		}
		ct := "application/octet-stream"
		if out.ContentType != nil && *out.ContentType != "" {
			ct = *out.ContentType
		} else {
			ct = http.DetectContentType(data)
		}
		return data, ct, nil
	}

	target := filepath.Join(s.localDir, filepath.FromSlash(cleanKey))
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, "", err
	}
	return data, http.DetectContentType(data), nil
}

// Delete removes an object from R2 or local storage.
func (s *Storage) Delete(ctx context.Context, key string) error {
	cleanKey, err := sanitizeKey(key)
	if err != nil {
		return err
	}

	if s.useR2 && s.s3Client != nil {
		_, err := s.s3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(s.bucketName),
			Key:    aws.String(cleanKey),
		})
		return err
	}

	target := filepath.Join(s.localDir, filepath.FromSlash(cleanKey))
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
