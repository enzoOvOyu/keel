// Package storage 只封装 S3 字节操作；调用模块负责租户/项目授权与元数据生命周期。
package storage

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"io"
	"net/http"
	"time"
)

type Config struct {
	HTTPClient                                                 *http.Client
	Endpoint, Region, Bucket, AccessKey, SecretKey, Encryption string
	PathStyle                                                  bool
	MaxBytes                                                   int64
	PresignTTL                                                 time.Duration
}
type ObjectStore interface {
	Put(context.Context, string, io.Reader, int64, string, string) error
	Get(context.Context, string) (io.ReadCloser, error)
	Head(context.Context, string) (*s3.HeadObjectOutput, error)
	Delete(context.Context, string) error
}
type Store struct {
	client *s3.Client
	cfg    Config
}

func New(ctx context.Context, c Config) (*Store, error) {
	if c.Endpoint == "" || c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
		return nil, errors.New("storage configuration incomplete")
	}
	if c.MaxBytes <= 0 {
		c.MaxBytes = 64 << 20
	}
	if c.PresignTTL <= 0 || c.PresignTTL > 15*time.Minute {
		c.PresignTTL = 5 * time.Minute
	}
	if c.Encryption != "" && c.Encryption != "AES256" {
		return nil, errors.New("unsupported storage encryption")
	}
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(c.Region), config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, "")))
	if err != nil {
		return nil, err
	}
	return &Store{client: s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(c.Endpoint)
		o.UsePathStyle = c.PathStyle
		if c.HTTPClient != nil {
			o.HTTPClient = c.HTTPClient
		}
	}), cfg: c}, nil
}
func (s *Store) Ping(ctx context.Context) error {
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: &s.cfg.Bucket})
	return err
}

// checksum 是调用方流式计算的 SHA-256 base64；S3 校验后返回校验值，不能把 multipart ETag 当内容哈希。
func (s *Store) Put(ctx context.Context, key string, body io.Reader, size int64, contentType, checksum string) error {
	hash, err := base64.StdEncoding.DecodeString(checksum)
	if err != nil || len(hash) != sha256.Size || size < 0 || size > s.cfg.MaxBytes {
		return errors.New("invalid object size or checksum")
	}
	input := &s3.PutObjectInput{Bucket: &s.cfg.Bucket, Key: &key, Body: body, ContentLength: &size, ContentType: &contentType, ChecksumSHA256: &checksum}
	if s.cfg.Encryption != "" {
		input.ServerSideEncryption = types.ServerSideEncryption(s.cfg.Encryption)
	}
	out, err := s.client.PutObject(ctx, input)
	if err != nil {
		return err
	}
	if aws.ToString(out.ChecksumSHA256) != checksum {
		return errors.New("storage checksum mismatch")
	}
	return nil
}
func (s *Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &s.cfg.Bucket, Key: &key})
	if err != nil {
		return nil, err
	}
	return out.Body, nil
}
func (s *Store) Head(ctx context.Context, key string) (*s3.HeadObjectOutput, error) {
	return s.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &s.cfg.Bucket, Key: &key, ChecksumMode: types.ChecksumModeEnabled})
}
func (s *Store) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &s.cfg.Bucket, Key: &key})
	return err
}

func (s *Store) DeletePrefix(ctx context.Context, prefix string) error {
	if prefix == "" {
		return errors.New("object prefix is empty")
	}
	for {
		page, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket: &s.cfg.Bucket, Prefix: &prefix, MaxKeys: aws.Int32(1000),
		})
		if err != nil || len(page.Contents) == 0 {
			return err
		}
		objects := make([]types.ObjectIdentifier, 0, len(page.Contents))
		for _, object := range page.Contents {
			objects = append(objects, types.ObjectIdentifier{Key: object.Key})
		}
		result, err := s.client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: &s.cfg.Bucket, Delete: &types.Delete{Objects: objects, Quiet: aws.Bool(true)},
		})
		if err != nil {
			return err
		}
		if len(result.Errors) > 0 {
			return errors.New("some project objects could not be deleted")
		}
	}
}
func (s *Store) PresignGet(ctx context.Context, key string) (string, error) {
	out, err := s3.NewPresignClient(s.client).PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &s.cfg.Bucket, Key: &key}, s3.WithPresignExpires(s.cfg.PresignTTL))
	if err != nil {
		return "", err
	}
	return out.URL, nil
}
