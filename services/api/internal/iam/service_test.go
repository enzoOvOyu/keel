package iam

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/auth"
	"os"
	"testing"
)

func TestIdentityBoundaries(t *testing.T) {
	if os.Getenv("INTEGRATION") != "1" {
		t.Skip("requires migrated isolated DB")
	}
	ctx := context.Background()
	pool, e := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	s := &Service{Pool: pool}
	password := "Integration-only-password-123!"
	if e = s.Bootstrap(ctx, "phase1-admin", password); e != nil {
		t.Fatal(e)
	}
	if e = s.Bootstrap(ctx, "another", password); !errors.Is(e, ErrConflict) {
		t.Fatal("bootstrap reused", e)
	}
	token, p, e := s.Login(ctx, "phase1-admin", password, "test", "request")
	if e != nil || !p.User.MustChange || !p.Has("platform.roles.manage") {
		t.Fatal("bootstrap login", e)
	}
	// 成功登录超过旧账号阈值后仍可登录，不累计为失败锁定。
	for range 12 {
		if _, _, e := s.Login(ctx, "phase1-admin", password, "success-regression", "request"); e != nil {
			t.Fatal("successful logins consumed failure quota", e)
		}
	}
	if _, _, e = s.Login(ctx, "phase1-admin", "wrong", "test", "request"); !errors.Is(e, ErrCredentials) {
		t.Fatal("credentials", e)
	}
	e = s.Mutate(ctx, Audit{Action: "test", Outcome: "success"}, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `UPDATE iam.app_user SET status='inactive' WHERE user_id=$1`, p.User.ID)
		return e
	})
	if !errors.Is(e, ErrConflict) {
		t.Fatal("last admin removed", e)
	}
	if _, e = s.Authenticate(ctx, token); e != nil {
		t.Fatal("rollback lost session", e)
	}
	hash, _ := auth.Hash(password)
	user, ta, tb := uuid.New(), uuid.New(), uuid.New()
	var role uuid.UUID
	e = pool.QueryRow(ctx, `SELECT role_id FROM iam.role WHERE name='Tenant Admin'`).Scan(&role)
	if e != nil {
		t.Fatal(e)
	}
	e = s.Mutate(ctx, Audit{Action: "test.create", Outcome: "success"}, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `INSERT INTO iam.app_user(user_id,username,display_name,email,password_hash) VALUES($1,'tenant-user','Tenant user','',$2)`, user, hash); e != nil {
			return e
		}
		for _, id := range []uuid.UUID{ta, tb} {
			if _, e := tx.Exec(ctx, `INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,$2,$2)`, id, id.String()); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO iam.membership VALUES($1,$2)`, id, p.User.ID); e != nil {
				return e
			}
			if e := s.Grant(ctx, tx, Binding{ID: uuid.New(), UserID: p.User.ID, RoleID: role, TenantID: &id}); e != nil {
				return e
			}
		}
		if _, e := tx.Exec(ctx, `INSERT INTO iam.membership VALUES($1,$2)`, ta, user); e != nil {
			return e
		}
		return s.Grant(ctx, tx, Binding{ID: uuid.New(), UserID: user, RoleID: role, TenantID: &ta})
	})
	if e != nil {
		t.Fatal(e)
	}
	_, tenantUser, e := s.Login(ctx, "tenant-user", password, "test-tenant", "request")
	if e != nil || tenantUser.Has("platform.users.manage") || !tenantUser.Has("tenant.members.manage") {
		t.Fatal("tenant permission boundary", e)
	}
	if e = s.AuthorizeProject(ctx, p, ta, uuid.New(), nil, "project.read"); !errors.Is(e, ErrDenied) {
		t.Fatal("platform bypassed project membership")
	}
	if e = s.AuthorizeProject(ctx, tenantUser, tb, uuid.New(), nil, "project.read"); !errors.Is(e, ErrDenied) {
		t.Fatal("cross tenant project access")
	}
	exerciseHTTP(t, s, password, ta, tb)
	exerciseOIDC(t, s, user, ta)
	exerciseConcurrentTenantAdmins(t, s)
	exerciseProjectBoundary(t, s, tenantUser, ta)
	if _, e = pool.Exec(ctx, `UPDATE platform.audit_event SET outcome='changed'`); e == nil {
		t.Fatal("audit mutable")
	}
	if _, e = pool.Exec(ctx, `DELETE FROM iam.session WHERE user_id=$1`, p.User.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Authenticate(ctx, token); !errors.Is(e, ErrCredentials) {
		t.Fatal("session revocation ignored")
	}
}

func exerciseConcurrentTenantAdmins(t *testing.T, s *Service) {
	t.Helper()
	ctx := t.Context()
	tenant := uuid.New()
	users := []uuid.UUID{uuid.New(), uuid.New()}
	e := s.Mutate(ctx, Audit{Action: "fixture.concurrent_admins", Outcome: "success"}, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, `INSERT INTO iam.tenant(tenant_id,name,code) VALUES($1,'Concurrency fixture',$2)`, tenant, tenant.String()); e != nil {
			return e
		}
		for _, user := range users {
			if _, e := tx.Exec(ctx, `INSERT INTO iam.app_user(user_id,username,display_name,email) VALUES($1,$2,'Fixture','')`, user, user.String()); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO iam.membership VALUES($1,$2)`, tenant, user); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO iam.role_binding(binding_id,user_id,role_id,tenant_id) SELECT $1,$2,role_id,$3 FROM iam.role WHERE name='Tenant Admin'`, uuid.New(), user, tenant); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, user := range users {
		go func() {
			<-start
			results <- s.Mutate(ctx, Audit{Action: "fixture.revoke", Outcome: "success"}, func(tx pgx.Tx) error {
				_, e := tx.Exec(ctx, `DELETE FROM iam.role_binding WHERE user_id=$1 AND tenant_id=$2`, user, tenant)
				return e
			})
		}()
	}
	close(start)
	success, conflicts := 0, 0
	for range users {
		e := <-results
		if e == nil {
			success++
		} else if errors.Is(e, ErrConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatalf("last tenant admin race: successes=%d conflicts=%d", success, conflicts)
	}
}

type projectFixture struct{ tenant, project, deployment uuid.UUID }

func (f projectFixture) ValidateScope(_ context.Context, tenant, project uuid.UUID, deployment *uuid.UUID) error {
	if tenant != f.tenant || project != f.project || (deployment != nil && *deployment != f.deployment) {
		return ErrDenied
	}
	return nil
}
func exerciseProjectBoundary(t *testing.T, s *Service, p Principal, tenant uuid.UUID) {
	t.Helper()
	ctx := t.Context()
	fixture := projectFixture{tenant, uuid.New(), uuid.New()}
	s.Projects = fixture
	defer func() { s.Projects = nil }()
	var role uuid.UUID
	if e := s.Pool.QueryRow(ctx, `SELECT role_id FROM iam.role WHERE name='Observer'`).Scan(&role); e != nil {
		t.Fatal(e)
	}
	binding := Binding{ID: uuid.New(), UserID: p.User.ID, RoleID: role, TenantID: &tenant, ProjectID: &fixture.project}
	if e := s.Mutate(ctx, Audit{Action: "fixture.project_grant", Outcome: "success"}, func(tx pgx.Tx) error { return s.Grant(ctx, tx, binding) }); e != nil {
		t.Fatal(e)
	}
	if e := s.AuthorizeProject(ctx, p, tenant, fixture.project, &fixture.deployment, "project.read"); e != nil {
		t.Fatal("valid project scope rejected", e)
	}
	wrong := uuid.New()
	if e := s.AuthorizeProject(ctx, p, tenant, fixture.project, &wrong, "project.read"); !errors.Is(e, ErrDenied) {
		t.Fatal("deployment scope bypass", e)
	}
	if e := s.AuthorizeProject(ctx, p, tenant, wrong, nil, "project.read"); !errors.Is(e, ErrDenied) {
		t.Fatal("project scope bypass", e)
	}
	if e := s.Mutate(ctx, Audit{Action: "fixture.project_revoke", Outcome: "success"}, func(tx pgx.Tx) error {
		_, e := tx.Exec(ctx, `DELETE FROM iam.role_binding WHERE binding_id=$1`, binding.ID)
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if e := s.AuthorizeProject(ctx, p, tenant, fixture.project, nil, "project.read"); !errors.Is(e, ErrDenied) {
		t.Fatal("revoked project permission cached", e)
	}
}
