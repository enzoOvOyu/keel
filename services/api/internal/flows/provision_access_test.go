package flows

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
)

// 针对隔离的装机目标走真实 SSH 握手和序列号读取。仅加载本次测试的临时密钥。
func TestProvisionFirstBootLoginOverSSH(t *testing.T) {
	host := os.Getenv("KEEL_TEST_PXE_SSH_TARGET")
	if host == "" {
		t.Skip("requires an isolated SSH target")
	}
	key, err := os.ReadFile(os.Getenv("KEEL_TEST_PXE_SSH_HOST_PUBLIC"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	p := uuid.New()
	profile := scriptSSHProfile{ID: "firstboot-test", Name: "First boot", Projects: []string{p.String()}, KeySecret: "KEEL_TEST_PXE_SSH_IDENTITY", Image: "sha256:test", Network: "isolated", KnownHosts: host + " " + string(key)}
	profiles, err := json.Marshal([]scriptSSHProfile{profile})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("KEEL_FLOWS_SCRIPT_SSH_PROFILES", string(profiles))
	s := &Service{IAM: &iam.Service{Pool: pool}}
	serial := os.Getenv("KEEL_TEST_PXE_SSH_SERIAL")
	if serial == "" {
		t.Fatal("missing target serial")
	}
	if err := s.VerifyProvisionLogin(ctx, p, profile.ID, "root", host, string(key), serial); err != nil {
		t.Fatal(err)
	}
	if err := s.VerifyProvisionLogin(ctx, p, profile.ID, "root", host, string(key), serial+"-other"); err == nil {
		t.Fatal("accepted another hardware identity")
	}
}
