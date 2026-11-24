package provision

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"mime/multipart"
	"slices"
	"strings"

	"keel/services/api/internal/iam"
)

const firmwareSignatureLimit = 64 << 10

type firmwareSignatureEvidence struct {
	Method, SignerFingerprint string
}

func firmwareMultipartSignature(form *multipart.Form, hash []byte, roots *x509.CertPool) (firmwareSignatureEvidence, error) {
	signatures := form.File["signature"]
	certificates := form.File["signing_certificate"]
	if len(signatures) == 0 && len(certificates) == 0 {
		return firmwareSignatureEvidence{}, nil
	}
	if len(signatures) != 1 || len(certificates) != 1 {
		return firmwareSignatureEvidence{}, iam.Invalid
	}
	if roots == nil {
		return firmwareSignatureEvidence{}, businessFailure(422, "PROVISION_FIRMWARE_SIGNING_TRUST_REQUIRED", "No trusted code-signing root is configured for this vendor")
	}
	read := func(part *multipart.FileHeader) ([]byte, error) {
		if part.Size <= 0 || part.Size > firmwareSignatureLimit {
			return nil, iam.Invalid
		}
		file, err := part.Open()
		if err != nil {
			return nil, err
		}
		defer file.Close()
		return io.ReadAll(io.LimitReader(file, firmwareSignatureLimit+1))
	}
	sig, err := read(signatures[0])
	if err != nil {
		return firmwareSignatureEvidence{}, err
	}
	certs, err := read(certificates[0])
	if err != nil {
		return firmwareSignatureEvidence{}, err
	}
	out, err := checkFirmwareSignature(hash, sig, certs, roots)
	if err != nil {
		return firmwareSignatureEvidence{}, businessFailure(422, "PROVISION_FIRMWARE_SIGNATURE_INVALID", "The firmware signature or vendor code-signing certificate could not be verified")
	}
	return out, nil
}

func checkFirmwareSignature(hash, signature, certificates []byte, roots *x509.CertPool) (firmwareSignatureEvidence, error) {
	var out firmwareSignatureEvidence
	var leaf *x509.Certificate
	intermediate := x509.NewCertPool()
	for len(strings.TrimSpace(string(certificates))) > 0 {
		var block *pem.Block
		block, certificates = pem.Decode(certificates)
		if block == nil || block.Type != "CERTIFICATE" {
			return out, errors.New("invalid signing chain")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return out, err
		}
		if leaf == nil {
			leaf = cert
		} else {
			intermediate.AddCert(cert)
		}
	}
	if leaf == nil || roots == nil || leaf.IsCA || leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 || !slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageCodeSigning) ||
		len(hash) != sha256.Size {
		return out, errors.New("a trusted leaf signing certificate is required")
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, Intermediates: intermediate, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageCodeSigning}}); err != nil {
		return out, err
	}
	switch key := leaf.PublicKey.(type) {
	case *ecdsa.PublicKey:
		if key.Params().BitSize < 256 || !ecdsa.VerifyASN1(key, hash, signature) {
			return out, errors.New("invalid ECDSA signature")
		}
		out.Method = "ecdsa_sha256"
	case *rsa.PublicKey:
		if key.N.BitLen() < 2048 || rsa.VerifyPKCS1v15(key, crypto.SHA256, hash, signature) != nil {
			return out, errors.New("invalid RSA signature")
		}
		out.Method = "rsa_pkcs1v15_sha256"
	default:
		return out, errors.New("unsupported firmware signing key")
	}
	fingerprint := sha256.Sum256(leaf.Raw)
	out.SignerFingerprint = hex.EncodeToString(fingerprint[:])
	return out, nil
}
