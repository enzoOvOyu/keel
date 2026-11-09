package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/platform/admin"
	"keel/services/api/internal/platform/aigateway"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/platform/egress"
	"keel/services/api/internal/platform/httpapi"
	"keel/services/api/internal/platform/secretstore"
	"keel/services/api/internal/platform/storage"
	"keel/services/api/internal/platform/telemetry"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		slog.Error("startup_failed", "error_code", "STARTUP_FAILED")
		os.Exit(1)
	}
}
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	logger, shutdown, err := telemetry.New(ctx, os.Getenv("KEEL_ENVIRONMENT"))
	if err != nil {
		return err
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdown(c)
	}()
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("database configuration missing")
	}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	check := func(c context.Context) error {
		var ok bool
		err := pool.QueryRow(c, `SELECT to_regclass('platform.secret_record') IS NOT NULL AND to_regclass('kickoff.job') IS NOT NULL AND (SELECT count(*)=2 FROM pg_extension WHERE extname IN ('btree_gist','pg_trgm'))`).Scan(&ok)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("foundation migrations missing")
		}
		return nil
	}
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = check(startup)
	cancel()
	if err != nil {
		return err
	}
	version := os.Getenv("KEEL_SECRET_KEY_VERSION")
	if version == "" {
		version = "v1"
	}
	keys := map[string]string{}
	if raw := os.Getenv("KEEL_SECRET_PREVIOUS_KEYS"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &keys); err != nil {
			return errors.New("invalid previous keys")
		}
	}
	if keys == nil {
		return errors.New("invalid previous keys")
	}
	keys[version] = os.Getenv("KEEL_SECRET_MASTER_KEY")
	secrets, err := secretstore.New(database.New(pool), version, keys)
	if err != nil {
		return err
	}
	var storageProbe httpapi.Probe
	loadCredential := func(purpose, ref, initial string) (string, error) {
		identity := secretstore.Identity{Purpose: purpose, Scope: "platform", Owner: "storage"}
		var id uuid.UUID
		var err error
		if ref != "" {
			id, err = uuid.Parse(ref)
		} else if os.Getenv("KEEL_ENVIRONMENT") == "development" && secrets.Available() {
			id, err = secrets.Bootstrap(ctx, identity, []byte(initial))
		} else {
			return "", secretstore.ErrUnavailable
		}
		if err != nil {
			return "", err
		}
		value, err := secrets.Get(ctx, id, identity)
		defer clear(value)
		return string(value), err
	}
	access, accessErr := loadCredential("s3_access_key", os.Getenv("S3_ACCESS_KEY_REF"), os.Getenv("S3_ACCESS_KEY"))
	secret, secretErr := loadCredential("s3_secret_key", os.Getenv("S3_SECRET_KEY_REF"), os.Getenv("S3_SECRET_KEY"))
	if accessErr == nil && secretErr == nil {
		store, storeErr := storage.New(ctx, storage.Config{Endpoint: os.Getenv("S3_ENDPOINT"), Region: os.Getenv("S3_REGION"), Bucket: os.Getenv("S3_BUCKET"), AccessKey: access, SecretKey: secret, PathStyle: os.Getenv("S3_PATH_STYLE") != "false"})
		if storeErr == nil {
			storageProbe = store.Ping
		}
	}
	if storageProbe == nil {
		logger.Warn("storage_unavailable", "error_code", "STORAGE_CONFIGURATION_MISSING")
	}
	logsProbe := func(c context.Context) error {
		for _, endpoint := range []string{os.Getenv("LOKI_URL") + "/ready", os.Getenv("OTEL_HEALTH_URL")} {
			req, err := http.NewRequestWithContext(c, "GET", endpoint, nil)
			if err != nil {
				return err
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return err
			}
			_ = resp.Body.Close()
			if resp.StatusCode != 200 {
				return errors.New("logs unavailable")
			}
		}
		return nil
	}
	app := &httpapi.Server{Logger: logger, Database: check, Storage: storageProbe, Logs: logsProbe, Secrets: secrets.Available()}
	publicURL := os.Getenv("KEEL_PUBLIC_URL")
	if publicURL == "" {
		publicURL = "http://localhost:5174"
	}
	identity := &iam.Service{Pool: pool}
	identityHTTP := &iam.HTTP{Service: identity, PublicURL: publicURL, Secure: os.Getenv("KEEL_ENVIRONMENT") != "development"}
	policy := egress.Policy{TrustedHosts: map[string]bool{}}
	for _, host := range strings.Split(os.Getenv("KEEL_TRUSTED_EGRESS_HOSTS"), ",") {
		if host != "" {
			policy.TrustedHosts[host] = true
		}
	}
	oidcAdmin := &iam.OIDC{HTTP: identityHTTP, Secrets: secrets, Policy: policy}
	gateway := &aigateway.Gateway{Pool: pool, Secrets: secrets, Policy: policy}
	platformAdmin := &admin.Admin{HTTP: identityHTTP, Secrets: secrets, Gateway: gateway, Policy: policy, LokiURL: os.Getenv("LOKI_URL"), Development: os.Getenv("KEEL_ENVIRONMENT") == "development", StorageHosts: map[string]bool{"minio": true}}
	identityHTTP.Extra = func(mux *http.ServeMux, _ *iam.HTTP) { oidcAdmin.Register(mux); platformAdmin.Register(mux) }
	app.Register = identityHTTP.Register
	// 开发 bootstrap 仅初始化平台配置；后续保存的 Admin 配置优先并即时生效。
	if accessErr == nil && secretErr == nil {
		var accessRef, secretRef uuid.UUID
		_ = pool.QueryRow(ctx, `SELECT secret_ref FROM platform.secret_record WHERE purpose='s3_access_key' AND scope='platform' AND owner='storage'`).Scan(&accessRef)
		_ = pool.QueryRow(ctx, `SELECT secret_ref FROM platform.secret_record WHERE purpose='s3_secret_key' AND scope='platform' AND owner='storage'`).Scan(&secretRef)
		if accessRef != uuid.Nil && secretRef != uuid.Nil {
			_, err = pool.Exec(ctx, `INSERT INTO platform.storage_config(singleton,endpoint,region,bucket,path_style,max_bytes,access_secret_ref,secret_secret_ref,secret_owner) VALUES(true,$1,$2,$3,true,67108864,$4,$5,'storage') ON CONFLICT(singleton) DO NOTHING`, os.Getenv("S3_ENDPOINT"), os.Getenv("S3_REGION"), os.Getenv("S3_BUCKET"), accessRef, secretRef)
			if err != nil {
				return err
			}
		}
	}
	app.Storage = platformAdmin.StorageHealth
	worker := &jobs.Worker{Pool: pool, Concurrency: 2, Lease: 30 * time.Second, Handlers: map[string]jobs.Handler{}}
	go func() { _ = worker.Run(ctx) }()
	server := &http.Server{Addr: ":8080", Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 130 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	logger.Info("server_started", "module", "platform", "operation", "startup", "result", "success")
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	c, close := context.WithTimeout(context.Background(), 10*time.Second)
	defer close()
	return server.Shutdown(c)
}
