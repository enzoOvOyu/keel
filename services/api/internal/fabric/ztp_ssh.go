package fabric

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"
	"keel/services/api/internal/platform/secretstore"
)

//go:embed ztp_ssh.py
var ztpSSHProgram string

type ztpSSHKeys interface {
	Bootstrap(context.Context, secretstore.Identity, []byte) (uuid.UUID, error)
	Get(context.Context, uuid.UUID, secretstore.Identity) ([]byte, error)
}

type ztpSSHAccess struct {
	Username  string `json:"username"`
	Port      int    `json:"port"`
	PublicKey string `json:"public_key"`
}

var ztpSSHUsername = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

func (s *Service) ztpSigner(ctx context.Context, project uuid.UUID, initialize bool) (ssh.Signer, error) {
	var initial []byte
	if initialize {
		_, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		defer clear(private)
		encoded, err := x509.MarshalPKCS8PrivateKey(private)
		if err != nil {
			return nil, err
		}
		defer clear(encoded)
		initial = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})
		defer clear(initial)
	}
	identity := secretstore.Identity{Purpose: "fabric_ztp_ssh", Scope: "project", Owner: project.String()}
	ref, err := s.ZTPKeys.Bootstrap(ctx, identity, initial)
	if err != nil {
		return nil, err
	}
	key, err := s.ZTPKeys.Get(ctx, ref, identity)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	return ssh.ParsePrivateKey(key)
}

func ztpAccess(raw []byte) *ztpSSHAccess {
	var access ztpSSHAccess
	if len(raw) == 0 || json.Unmarshal(raw, &access) != nil || access.PublicKey == "" {
		return nil
	}
	return &access
}

func ztpHostKey(raw string) (ssh.PublicKey, error) {
	key, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(raw))
	if err != nil || len(options) != 0 || len(strings.TrimSpace(string(rest))) != 0 {
		return nil, fmt.Errorf("设备未回报可用的 SSH 主机公钥")
	}
	return key, nil
}

func verifyZTPSSH(ctx context.Context, host string, access ztpSSHAccess, hostPublicKey string, signer ssh.Signer) error {
	hostKey, err := ztpHostKey(hostPublicKey)
	if err != nil {
		return err
	}
	if net.ParseIP(host) == nil {
		return fmt.Errorf("设备未回报实际管理地址")
	}
	address := net.JoinHostPort(host, strconv.Itoa(access.Port))
	conn, err := (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	if err = conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	c, _, _, err := ssh.NewClientConn(conn, address, &ssh.ClientConfig{
		User: access.Username, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: ssh.FixedHostKey(hostKey),
	})
	if err == nil {
		_ = c.Close()
	}
	return err
}
