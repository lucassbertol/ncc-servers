package agent

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"net/http"
	"time"
)

const sendTimeout = 8 * time.Second

var errWrongPanel = errors.New("o certificado do painel não confere com o instalado")

// NewClient accepts only the panel that holds the pinned key. The name, the
// address and the validity of the certificate do not matter: the key does.
func NewClient(cfg Config) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		// The usual verification is replaced by the one below, which runs on
		// every connection, resumed ones included.
		InsecureSkipVerify: true,
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.PeerCertificates) == 0 {
				return errWrongPanel
			}
			sum := sha256.Sum256(state.PeerCertificates[0].RawSubjectPublicKeyInfo)
			if pinPrefix+base64.StdEncoding.EncodeToString(sum[:]) != cfg.Pin {
				return errWrongPanel
			}
			return nil
		},
	}
	return &http.Client{
		Transport:     transport,
		Timeout:       sendTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
