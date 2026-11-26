// Package secretstore 提供仅服务端可用的密文仓库；调用方必须先完成授权，scope/owner/purpose 精确绑定密文。
package secretstore

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/platform/database"
)

var ErrUnavailable = errors.New("secret store key unavailable")

type Identity struct{ Purpose, Scope, Owner string }
type SecretStore interface {
	Put(context.Context, Identity, []byte) (uuid.UUID, error)
	Get(context.Context, uuid.UUID, Identity) ([]byte, error)
	Rotate(context.Context, uuid.UUID, Identity) error
}
type Store struct {
	q      *database.Queries
	keys   map[string]cipher.AEAD
	active string
}

func New(q *database.Queries, active string, encodedKeys map[string]string) (*Store, error) {
	s := &Store{q: q, active: active, keys: map[string]cipher.AEAD{}}
	for version, encoded := range encodedKeys {
		if encoded == "" {
			continue
		}
		key, err := hex.DecodeString(encoded)
		if err != nil || len(key) != 32 || version == "" {
			return nil, errors.New("invalid secret key configuration")
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, err
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		s.keys[version] = aead
	}
	return s, nil
}
func (s *Store) Available() bool { return s.keys[s.active] != nil }

func (s *Store) WithTx(tx pgx.Tx) *Store {
	return &Store{q: s.q.WithTx(tx), keys: s.keys, active: s.active}
}

func aad(id uuid.UUID, identity Identity, version string) []byte {
	b, _ := json.Marshal([]string{id.String(), identity.Purpose, identity.Scope, identity.Owner, version})
	return b
}
func (s *Store) seal(id uuid.UUID, identity Identity, value []byte) ([]byte, []byte, error) {
	a := s.keys[s.active]
	if a == nil {
		return nil, nil, ErrUnavailable
	}
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return a.Seal(nil, nonce, value, aad(id, identity, s.active)), nonce, nil
}
func (s *Store) open(id uuid.UUID, identity Identity, version string, ciphertext, nonce []byte) ([]byte, error) {
	a := s.keys[version]
	if a == nil {
		return nil, ErrUnavailable
	}
	if len(nonce) != a.NonceSize() {
		return nil, errors.New("invalid secret nonce")
	}
	return a.Open(nil, nonce, ciphertext, aad(id, identity, version))
}
func (s *Store) Put(ctx context.Context, identity Identity, value []byte) (uuid.UUID, error) {
	if identity.Purpose == "" || identity.Scope == "" || identity.Owner == "" || len(value) == 0 {
		return uuid.Nil, errors.New("secret identity and value required")
	}
	id := uuid.New()
	ciphertext, nonce, err := s.seal(id, identity, value)
	if err != nil {
		return uuid.Nil, err
	}
	err = s.q.InsertSecret(ctx, database.InsertSecretParams{SecretRef: id, Purpose: identity.Purpose, Scope: identity.Scope, Owner: identity.Owner, Ciphertext: ciphertext, Nonce: nonce, KeyVersion: s.active})
	return id, err
}
func (s *Store) Get(ctx context.Context, id uuid.UUID, identity Identity) ([]byte, error) {
	row, err := s.q.GetSecret(ctx, database.GetSecretParams{SecretRef: id, Purpose: identity.Purpose, Scope: identity.Scope, Owner: identity.Owner})
	if err != nil {
		return nil, err
	}
	return s.open(id, identity, row.KeyVersion, row.Ciphertext, row.Nonce)
}
func (s *Store) Rotate(ctx context.Context, id uuid.UUID, identity Identity) error {
	row, err := s.q.GetSecret(ctx, database.GetSecretParams{SecretRef: id, Purpose: identity.Purpose, Scope: identity.Scope, Owner: identity.Owner})
	if err != nil {
		return err
	}
	value, err := s.open(id, identity, row.KeyVersion, row.Ciphertext, row.Nonce)
	if err != nil {
		return err
	}
	defer clear(value)
	ciphertext, nonce, err := s.seal(id, identity, value)
	if err != nil {
		return err
	}
	n, err := s.q.RotateSecret(ctx, database.RotateSecretParams{SecretRef: id, Ciphertext: ciphertext, Nonce: nonce, KeyVersion: s.active, KeyVersion_2: row.KeyVersion, Ciphertext_2: row.Ciphertext})
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("secret rotation conflict")
	}
	return nil
}

// Bootstrap 只为开发环境初次注入凭证；已有记录保持不变，轮换必须通过显式受控操作。
func (s *Store) Bootstrap(ctx context.Context, identity Identity, initial []byte) (uuid.UUID, error) {
	id, err := s.q.FindSecret(ctx, database.FindSecretParams{Purpose: identity.Purpose, Scope: identity.Scope, Owner: identity.Owner})
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	id, err = s.Put(ctx, identity, initial)
	if err != nil {
		// 另一实例可能先完成同一身份的 bootstrap；仍只读取同一服务身份。
		if existing, lookupErr := s.q.FindSecret(ctx, database.FindSecretParams{Purpose: identity.Purpose, Scope: identity.Scope, Owner: identity.Owner}); lookupErr == nil {
			return existing, nil
		}
	}
	return id, err
}
