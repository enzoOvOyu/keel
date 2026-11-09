package storage

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"github.com/google/uuid"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMinIO(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires MinIO")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	s, err := New(ctx, Config{Endpoint: os.Getenv("S3_ENDPOINT"), Region: os.Getenv("S3_REGION"), Bucket: os.Getenv("S3_BUCKET"), AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY"), PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	key := "tenant/" + uuid.NewString() + "/project/" + uuid.NewString() + "/foundation/2026/11/" + uuid.NewString() + "/test.txt"
	body := "foundation integration"
	hash := sha256.Sum256([]byte(body))
	sum := base64.StdEncoding.EncodeToString(hash[:])
	defer s.Delete(context.Background(), key)
	if err = s.Put(ctx, key, strings.NewReader(body), int64(len(body)), "text/plain", sum); err != nil {
		t.Fatal(err)
	}
	head, err := s.Head(ctx, key)
	if err != nil || head.ContentLength == nil || *head.ContentLength != int64(len(body)) {
		t.Fatal("head failed", err)
	}
	reader, err := s.Get(ctx, key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || string(got) != body {
		t.Fatal("get failed", err)
	}
	if err = s.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Head(ctx, key); err == nil {
		t.Fatal("delete failed")
	}
}
