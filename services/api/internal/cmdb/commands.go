package cmdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
)

type commandResult struct {
	Body   json.RawMessage
	Status int
	ID     uuid.UUID
	Replay bool
}

// receipt 与事实写入在同一事务提交。重放前重新授权，且先于乐观锁检查。
func (s *Service) command(r *http.Request, operation string, body any, authorize func(pgx.Tx, uuid.UUID) error, apply func(pgx.Tx) (commandResult, error)) (commandResult, error) {
	return s.commandInScope(r, iam.Current(r).TenantID, operation, body, authorize, apply)
}
func (s *Service) commandInScope(r *http.Request, tenant *uuid.UUID, operation string, body any, authorize func(pgx.Tx, uuid.UUID) error, apply func(pgx.Tx) (commandResult, error)) (commandResult, error) {
	return s.commandTransaction(r, tenant, operation, body, authorize, apply, false)
}

func (s *Service) commandTransaction(r *http.Request, tenant *uuid.UUID, operation string, body any, authorize func(pgx.Tx, uuid.UUID) error, apply func(pgx.Tx) (commandResult, error), repeatable bool) (commandResult, error) {
	var result commandResult
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 200 {
		return result, iam.Invalid
	}
	normalized, e := json.Marshal(body)
	if e != nil {
		return result, e
	}
	hash := sha256.Sum256(normalized)
	p := iam.Current(r)
	e = s.IAM.Transaction(r, operation, "cmdb", func(tx pgx.Tx) error {
		if repeatable {
			if _, e := tx.Exec(r.Context(), `SET TRANSACTION ISOLATION LEVEL REPEATABLE READ`); e != nil {
				return e
			}
		}
		// 事务级锁只串行化同一主体/操作/key，允许互不相关的批量并发。
		namespace := "global"
		scope := "global"
		if tenant != nil {
			namespace = tenant.String()
			scope = "tenant"
		}
		lock := namespace + p.UserID.String() + operation + key
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, lock); e != nil {
			return e
		}
		var stored []byte
		e := tx.QueryRow(r.Context(), `SELECT request_hash,response,status_code,resource_id FROM cmdb.command_receipt WHERE tenant_id IS NOT DISTINCT FROM $1 AND actor_id=$2 AND operation=$3 AND idempotency_key=$4`, tenant, p.UserID, operation, key).Scan(&stored, &result.Body, &result.Status, &result.ID)
		if e == nil {
			if e = authorize(tx, result.ID); e != nil {
				return e
			}
			if !bytes.Equal(stored, hash[:]) {
				return failure(409, "IDEMPOTENCY_CONFLICT", "This key was used with a different request")
			}
			result.Replay = true
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		result, e = apply(tx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.command_receipt(tenant_id,actor_id,operation,idempotency_key,request_hash,resource_id,response,status_code,scope) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, tenant, p.UserID, operation, key, hash[:], result.ID, result.Body, result.Status, scope)
		return e
	})
	return result, e
}
