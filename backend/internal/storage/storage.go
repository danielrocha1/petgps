// Package storage abstrai o armazenamento de fotos: disco local (desenvolvimento)
// ou S3 compatível (Cloudflare R2, AWS S3, MinIO).
package storage

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Storage interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Delete(ctx context.Context, key string) error
	URL(key string) string
}

// ---------------------------------------------------------------- Local

type Local struct {
	Dir     string
	BaseURL string // ex.: http://localhost:8080/media
}

func (l *Local) path(key string) (string, error) {
	if strings.Contains(key, "..") || strings.HasPrefix(key, "/") {
		return "", errors.New("chave inválida")
	}
	return filepath.Join(l.Dir, filepath.FromSlash(key)), nil
}

func (l *Local) Put(_ context.Context, key string, data []byte, _ string) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o640)
}

func (l *Local) Delete(_ context.Context, key string) error {
	p, err := l.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (l *Local) URL(key string) string { return l.BaseURL + "/" + key }

// ---------------------------------------------------------------- S3 / R2

type S3 struct {
	client  *minio.Client
	bucket  string
	baseURL string
}

func NewS3(endpoint, bucket, accessKey, secretKey, publicBaseURL string) (*S3, error) {
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" || publicBaseURL == "" {
		return nil, errors.New("S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY, S3_SECRET_KEY e S3_PUBLIC_BASE_URL são obrigatórios")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return nil, errors.New("S3_ENDPOINT inválido (use https://<conta>.r2.cloudflarestorage.com)")
	}
	cl, err := minio.New(u.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: u.Scheme == "https",
		Region: "auto",
	})
	if err != nil {
		return nil, err
	}
	return &S3{client: cl, bucket: bucket, baseURL: publicBaseURL}, nil
}

func (s *S3) Put(ctx context.Context, key string, data []byte, ct string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: ct, CacheControl: "public, max-age=31536000, immutable"})
	return err
}

func (s *S3) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

func (s *S3) URL(key string) string { return s.baseURL + "/" + key }
