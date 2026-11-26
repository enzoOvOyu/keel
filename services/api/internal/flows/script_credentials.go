package flows

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/ssh"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/secretstore"
)

var scriptRunnerImage = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

func projectScriptRunner() (string, string, error) {
	image := os.Getenv("KEEL_FLOWS_SCRIPT_SSH_IMAGE")
	network := os.Getenv("KEEL_FLOWS_SCRIPT_SSH_NETWORK")
	if !scriptRunnerImage.MatchString(image) || strings.TrimSpace(network) == "" {
		return "", "", &iam.Failure{Status: 503, Code: "SCRIPT_SSH_RUNTIME", Message: "The Keel SSH runner image and management network are not configured"}
	}
	return image, network, nil
}

func scriptKeyIdentity(project uuid.UUID, credential string) secretstore.Identity {
	return secretstore.Identity{Purpose: "flows_script_ssh", Scope: project.String(), Owner: credential}
}

func validateSSHProfile(in *f.ScriptSSHProfileCreate) error {
	if in.PrivateKey == nil {
		return iam.Invalid
	}
	in.Name = strings.TrimSpace(in.Name)
	key := strings.TrimSpace(strings.ReplaceAll(*in.PrivateKey, "\r\n", "\n"))
	in.PrivateKey = &key
	in.KnownHosts = strings.TrimSpace(strings.ReplaceAll(in.KnownHosts, "\r\n", "\n"))
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 || len(key) > 32768 || len(in.KnownHosts) > 262144 {
		return iam.Invalid
	}
	if _, err := ssh.ParseRawPrivateKey([]byte(key + "\n")); err != nil {
		return trialProblem("SCRIPT_SSH_PRIVATE_KEY_INVALID", "Paste a valid SSH private key without a passphrase")
	}
	count := 0
	for _, line := range bytes.Split([]byte(in.KnownHosts), []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		if _, hosts, _, _, _, err := ssh.ParseKnownHosts(line); err != nil || len(hosts) == 0 {
			return trialProblem("SCRIPT_SSH_KNOWN_HOSTS_INVALID", "Paste trusted OpenSSH known_hosts entries for the target hosts")
		}
		count++
	}
	if count == 0 {
		return trialProblem("SCRIPT_SSH_KNOWN_HOSTS_INVALID", "Provide at least one trusted SSH host key")
	}
	return nil
}

func (s *Service) createScriptSSHProfile(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "flows.manage", true)
	if err != nil {
		return err
	}
	var in f.ScriptSSHProfileCreate
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if err = validateSSHProfile(&in); err != nil {
		return err
	}
	image, _, err := projectScriptRunner()
	if err != nil {
		return err
	}
	if s.Secrets == nil || !s.Secrets.Available() {
		return iam.Unavailable
	}
	id := uuid.New()
	ctx := r.Context()
	err = s.IAM.Transaction(r, "flows.script_ssh_profile.create", id.String(), func(tx pgx.Tx) error {
		key := []byte(*in.PrivateKey)
		defer clear(key)
		ref, err := s.Secrets.WithTx(tx).Put(ctx, scriptKeyIdentity(p, id.String()), key)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO flows.project_ssh_profile(project_id,profile_id,name,secret_ref,known_hosts) VALUES($1,$2,$3,$4,$5)`, p, id, in.Name, ref, in.KnownHosts)
		if err == nil {
			iam.Audit(r, nil, map[string]any{"credential_ref": id, "name": in.Name})
		}
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusCreated, f.ScriptSSHProfile{CredentialRef: id.String(), Name: in.Name, ImageRef: image})
	return nil
}

func (s *Service) projectScriptProfiles(ctx context.Context, p uuid.UUID) ([]scriptSSHProfile, error) {
	profiles, err := scriptProfiles(p)
	if err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT profile_id,name,secret_ref,known_hosts
		FROM flows.project_ssh_profile WHERE project_id=$1 ORDER BY name,profile_id`, p)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var profile scriptSSHProfile
		if err := rows.Scan(&id, &profile.Name, &profile.SecretRef, &profile.KnownHosts); err != nil {
			return nil, err
		}
		profile.ID = id.String()
		profile.Image, profile.Network, err = projectScriptRunner()
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, rows.Err()
}
