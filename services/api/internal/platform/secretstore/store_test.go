package secretstore

import (
	"bytes"
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/platform/database"
	"os"
	"strings"
	"testing"
)

func TestEncryptionAndKeyVersions(t *testing.T) {
	keys := map[string]string{"v1": strings.Repeat("01", 32), "v2": strings.Repeat("02", 32)}
	s, err := New(nil, "v1", keys)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	identity := Identity{"s3", "platform", "storage"}
	value := []byte("test-sensitive-value")
	ct, nonce, err := s.seal(id, identity, value)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ct, value) {
		t.Fatal("plaintext persisted")
	}
	s.active = "v2"
	got, err := s.open(id, identity, "v1", ct, nonce)
	if err != nil || !bytes.Equal(got, value) {
		t.Fatal("old key unreadable")
	}
	if _, err = s.open(uuid.New(), identity, "v1", ct, nonce); err == nil {
		t.Fatal("record substitution accepted")
	}
	if _, err = s.open(id, Identity{"s3", "other", "storage"}, "v1", ct, nonce); err == nil {
		t.Fatal("scope substitution accepted")
	}
	ct[0] ^= 1
	if _, err = s.open(id, identity, "v1", ct, nonce); err == nil {
		t.Fatal("tamper accepted")
	}
	missing, _ := New(nil, "v1", nil)
	if _, _, err = missing.seal(id, identity, value); !errors.Is(err, ErrUnavailable) {
		t.Fatal("missing key accepted")
	}
	if _, err = New(nil, "v1", map[string]string{"v1": "invalid"}); err == nil {
		t.Fatal("invalid key accepted")
	}
}
func TestPostgresRoundtripRotation(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires migrated test database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s, _ := New(database.New(pool), "v1", map[string]string{"v1": strings.Repeat("01", 32), "v2": strings.Repeat("02", 32)})
	identity := Identity{"test", "test", "test"}
	value := []byte("test-sensitive-value")
	id, err := s.Put(ctx, identity, value)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DELETE FROM platform.secret_record WHERE secret_ref=$1", id)
	if existing, err := s.Bootstrap(ctx, identity, []byte("changed-env")); err != nil || existing != id {
		t.Fatal("bootstrap replaced existing credential")
	}
	if _, err = s.Get(ctx, id, Identity{"test", "wrong", "test"}); err == nil {
		t.Fatal("wrong scope accepted")
	}
	s.active = "v2"
	if err = s.Rotate(ctx, id, identity); err != nil {
		t.Fatal(err)
	}
	delete(s.keys, "v1")
	got, err := s.Get(ctx, id, identity)
	if err != nil || !bytes.Equal(got, value) {
		t.Fatal("rotation failed", err)
	}
	var version string
	var ct []byte
	if err = pool.QueryRow(ctx, "SELECT key_version,ciphertext FROM platform.secret_record WHERE secret_ref=$1", id).Scan(&version, &ct); err != nil || version != "v2" || bytes.Contains(ct, value) {
		t.Fatal("invalid persisted secret")
	}
}
