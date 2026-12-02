package flows

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"keel/services/api/internal/iam"
)

// The installer only receives the public half. Secret-store access stays in the SSH executor.
func (s *Service) provisionSigner(ctx context.Context, project uuid.UUID, ref string) (ssh.Signer, string, error) {
	profiles, err := s.projectScriptProfiles(ctx, project)
	if err != nil {
		return nil, "", err
	}
	for _, profile := range profiles {
		if profile.ID != ref {
			continue
		}
		var key []byte
		if profile.SecretRef != uuid.Nil && s.Secrets != nil {
			key, err = s.Secrets.Get(ctx, profile.SecretRef, scriptKeyIdentity(project, ref))
		} else if profile.KeySecret != "" {
			key = []byte(os.Getenv(profile.KeySecret))
		}
		if err != nil {
			return nil, "", err
		}
		defer clear(key)
		if len(key) == 0 {
			return nil, "", trialProblem("PXE_SSH_KEY_UNAVAILABLE", "请选择已在本项目保存密钥的 SSH 执行配置")
		}
		signer, err := ssh.ParsePrivateKey(append(key, '\n'))
		return signer, profile.KnownHosts, err
	}
	return nil, "", iam.Missing
}

func (s *Service) ProvisionLoginPublicKey(ctx context.Context, actor iam.Principal, ref string) (string, error) {
	ref, err := s.ResolveScriptCredential(ctx, actor, ref)
	if err != nil {
		return "", err
	}
	signer, _, err := s.provisionSigner(ctx, *actor.ProjectID, ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), nil
}

// The first-boot ticket binds the reported public host key to this installation attempt.
// An existing project pin (including a revocation) always takes precedence over enrollment.
func (s *Service) VerifyProvisionLogin(ctx context.Context, project uuid.UUID, ref, user, ip, reportedKey, serial string) error {
	signer, pins, err := s.provisionSigner(ctx, project, ref)
	if err != nil {
		return err
	}
	key, _, _, rest, err := ssh.ParseAuthorizedKey([]byte(reportedKey))
	if err != nil || key.Type() != ssh.KeyAlgoED25519 || len(rest) != 0 {
		return iam.Invalid
	}
	f, err := os.CreateTemp("", "keel-pxe-known-hosts-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(pins + "\n")
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	check, err := knownhosts.New(f.Name())
	if err != nil {
		return err
	}
	host := net.JoinHostPort(ip, "22")
	cfg := &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyAlgorithms: []string{ssh.KeyAlgoED25519},
		HostKeyCallback: func(host string, addr net.Addr, actual ssh.PublicKey) error {
			if e := ssh.FixedHostKey(key)(host, addr, actual); e != nil {
				return e
			}
			e := check(host, addr, actual)
			var unknown *knownhosts.KeyError
			if errors.As(e, &unknown) && len(unknown.Want) == 0 {
				return nil
			}
			return e
		}}
	deadline, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	conn, err := new(net.Dialer).DialContext(deadline, "tcp", host)
	if err != nil {
		return err
	}
	defer conn.Close()
	until, _ := deadline.Deadline()
	if err = conn.SetDeadline(until); err != nil {
		return err
	}
	c, ch, req, err := ssh.NewClientConn(conn, host, cfg)
	if err != nil {
		return err
	}
	client := ssh.NewClient(c, ch, req)
	defer client.Close()
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	cmd := "for f in /sys/class/dmi/id/product_serial /proc/device-tree/serial-number; do if test -r \"$f\"; then tr -d '\\000' < \"$f\"; exit 0; fi; done; exit 1"
	if user != "root" {
		cmd = "sudo -n -- sh -c " + shellQuoteForProbe(cmd)
	}
	out, err := session.Output(cmd)
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(string(out)), strings.TrimSpace(serial)) {
		return errors.New("SSH serial differs from the installed server")
	}
	return nil
}

func shellQuoteForProbe(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
