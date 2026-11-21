// Export a small, explicitly selected set of approved originals from the active
// pack for a RAGFlow publication. Project source documents are a separate store.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/platform/storage"
)

type source struct {
	Revision uuid.UUID      `json:"source_revision_id"`
	File     string         `json:"file"`
	Checksum string         `json:"sha256"`
	Domain   string         `json:"domain"`
	Metadata map[string]any `json:"metadata"`
}

func main() {
	dir := flag.String("out", "", "new output directory")
	domain := flag.String("domain", "", "RAGFlow dataset domain")
	flag.Parse()
	if err := run(*dir, *domain, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir, domain string, args []string) error {
	if dir == "" || domain == "" || len(args) == 0 {
		return errors.New("provide -out, -domain and approved source revision IDs")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	store, err := storage.New(ctx, storage.Config{Endpoint: os.Getenv("S3_ENDPOINT"), Region: os.Getenv("S3_REGION"),
		Bucket: os.Getenv("S3_BUCKET"), PathStyle: os.Getenv("S3_PATH_STYLE") == "true",
		AccessKey: os.Getenv("S3_ACCESS_KEY"), SecretKey: os.Getenv("S3_SECRET_KEY")})
	if err != nil {
		return errors.New("invalid object storage configuration")
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	sources := []source{}
	seen := map[uuid.UUID]bool{}
	for _, arg := range args {
		revision, err := uuid.Parse(arg)
		if err != nil {
			return fmt.Errorf("invalid source revision %q", arg)
		}
		if seen[revision] {
			continue
		}
		seen[revision] = true
		var title, vendor, url, version, filename, key, checksum, applicability string
		var topics []string
		err = pool.QueryRow(ctx, `SELECT s.title,s.publisher,s.canonical_url,s.document_version,s.filename,s.object_key,s.checksum,s.applicability,s.domain_tags
 FROM platform.knowledge_source s JOIN platform.knowledge_pack p ON s.source_revision_id=ANY(p.source_revision_ids)
 JOIN platform.knowledge_active a USING(revision_id)
 WHERE s.source_revision_id=$1 AND s.state='approved' AND p.state='passed'`, revision).Scan(&title, &vendor, &url, &version, &filename, &key, &checksum, &applicability, &topics)
		if err != nil {
			return fmt.Errorf("%s is not an approved source in the active pack", revision)
		}
		file := revision.String() + strings.ToLower(filepath.Ext(filename))
		if err = exportOriginal(ctx, store, key, filepath.Join(dir, file), checksum); err != nil {
			return fmt.Errorf("export %s: %w", revision, err)
		}
		sources = append(sources, source{revision, file, checksum, domain, map[string]any{"title": title, "vendor": vendor, "source_url": url,
			"source_type": "keel_approved_original", "document_version": version, "applicability": applicability, "topic": topics, "approval_status": "approved"}})
	}
	output, err := json.MarshalIndent(sources, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), output, 0600)
}

func exportOriginal(ctx context.Context, store *storage.Store, key, path, checksum string) error {
	body, err := store.Get(ctx, key)
	if err != nil {
		return errors.New("approved original is unavailable in object storage")
	}
	defer body.Close()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, hash), body)
	closeErr := file.Close()
	if err != nil || closeErr != nil || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), checksum) {
		return errors.New("approved original could not be copied and verified")
	}
	return nil
}
