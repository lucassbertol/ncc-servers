// Package certs gives the panel its own certificate authority and the
// certificate it serves.
package certs

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// CAFile is the certificate to import in the browsers.
const CAFile = "ca.crt"

const (
	caKeyFile   = "ca.key"
	keyFile     = "server.key"
	certFile    = "server.crt"
	caYears     = 10
	leafLife    = 397 * 24 * time.Hour
	renewBefore = 30 * 24 * time.Hour
)

var randReader = rand.Reader

// The authority may only vouch for addresses of local networks.
var privateRanges = []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10",
	"127.0.0.0/8", "169.254.0.0/16", "::1/128", "fc00::/7", "fe80::/10"}

// NameSet is the names and addresses the panel answers by.
type NameSet struct {
	DNS []string
	IPs []net.IP
}

// Manager holds the authority and the current certificate of the panel.
type Manager struct {
	dir   string
	ca    *x509.Certificate
	caKey crypto.Signer
	key   crypto.Signer
	logf  func(string, ...any)

	mu      sync.RWMutex
	current *tls.Certificate
	leaf    *x509.Certificate
	skipped string // names already reported as left out
}

// Open loads the certificates of dir, creating them the first time, and makes
// sure the certificate of the panel covers names.
func Open(dir string, names NameSet, now time.Time, logf func(string, ...any)) (*Manager, error) {
	if _, err := os.Stat(filepath.Join(dir, CAFile)); errors.Is(err, fs.ErrNotExist) {
		if err := create(dir, names, now); err != nil {
			return nil, fmt.Errorf("criação do certificado: %w", err)
		}
	} else if err != nil {
		return nil, err
	}
	m, err := Load(dir)
	if err != nil {
		return nil, err
	}
	m.logf = logf
	if m.caKey, err = readKey(dir, caKeyFile); err != nil {
		return nil, err
	}
	if m.key, err = readKey(dir, keyFile); err != nil {
		return nil, err
	}
	if m.leaf != nil && !m.matchesKey(m.leaf) {
		m.leaf = nil
	}
	if _, err := m.Refresh(names, now); err != nil {
		return nil, err
	}
	return m, nil
}

// Load reads the public part, for showing it. It creates nothing.
func Load(dir string) (*Manager, error) {
	ca, err := readCert(dir, CAFile)
	if err != nil {
		return nil, fmt.Errorf("certificado não encontrado; inicie o painel primeiro: %w", err)
	}
	m := &Manager{dir: dir, ca: ca, logf: func(string, ...any) {}}
	if leaf, err := readCert(dir, certFile); err == nil && leaf.CheckSignatureFrom(ca) == nil {
		m.leaf = leaf
	}
	return m, nil
}

// create writes the keys and the authority. The authority certificate goes
// last: without it, an interrupted creation starts over.
func create(dir string, names NameSet, now time.Time) error {
	if _, err := newKey(dir, keyFile); err != nil {
		return err
	}
	caKey, err := newKey(dir, caKeyFile)
	if err != nil {
		return err
	}
	os.Remove(filepath.Join(dir, certFile))
	serial, err := newSerial()
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	tmpl := &x509.Certificate{
		SerialNumber:                serial,
		Subject:                     pkix.Name{CommonName: strings.TrimSpace("Monitor de servidores " + host)},
		NotBefore:                   now.Add(-24 * time.Hour), // clocks of other machines
		NotAfter:                    now.AddDate(caYears, 0, 0),
		KeyUsage:                    x509.KeyUsageCertSign,
		ExtKeyUsage:                 []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid:       true,
		IsCA:                        true,
		MaxPathLenZero:              true,
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         names.DNS,
	}
	for _, r := range privateRanges {
		_, network, err := net.ParseCIDR(r)
		if err != nil {
			return err
		}
		tmpl.PermittedIPRanges = append(tmpl.PermittedIPRanges, network)
	}
	for _, ip := range names.IPs {
		if !within(tmpl.PermittedIPRanges, ip) {
			bits := 128
			if v4 := ip.To4(); v4 != nil {
				ip, bits = v4, 32
			}
			tmpl.PermittedIPRanges = append(tmpl.PermittedIPRanges, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	der, err := x509.CreateCertificate(randReader, tmpl, tmpl, caKey.Public(), caKey)
	if err != nil {
		return err
	}
	return writePEM(dir, CAFile, "CERTIFICATE", der)
}

func within(ranges []*net.IPNet, ip net.IP) bool {
	return slices.ContainsFunc(ranges, func(n *net.IPNet) bool { return n.Contains(ip) })
}

// permitted separates the names the authority can vouch for.
func (m *Manager) permitted(names NameSet) (NameSet, []string) {
	var ok NameSet
	var out []string
	for _, d := range names.DNS {
		if slices.ContainsFunc(m.ca.PermittedDNSDomains, func(p string) bool { return d == p || strings.HasSuffix(d, "."+p) }) {
			ok.DNS = append(ok.DNS, d)
		} else {
			out = append(out, d)
		}
	}
	for _, ip := range names.IPs {
		if within(m.ca.PermittedIPRanges, ip) {
			ok.IPs = append(ok.IPs, ip)
		} else {
			out = append(out, ip.String())
		}
	}
	return ok, out
}

func fingerprintNames(dns []string, ips []net.IP) string {
	all := slices.Clone(dns)
	for _, ip := range ips {
		all = append(all, ip.String())
	}
	slices.Sort(all)
	return strings.Join(slices.Compact(all), " ")
}

func (m *Manager) matchesKey(c *x509.Certificate) bool {
	spki, err := x509.MarshalPKIXPublicKey(m.key.Public())
	return err == nil && bytes.Equal(spki, c.RawSubjectPublicKeyInfo)
}

// Refresh reissues the certificate of the panel when its names changed or it is
// about to expire. The key, and so the pin of the agents, stays the same.
func (m *Manager) Refresh(names NameSet, now time.Time) (bool, error) {
	names, left := m.permitted(names)
	m.mu.Lock()
	defer m.mu.Unlock()
	if report := strings.Join(left, " "); report != m.skipped {
		m.skipped = report
		if report != "" {
			m.logf("fora do certificado, pois a autoridade não os permite: %s", report)
		}
	}
	if m.leaf != nil && m.leaf.NotAfter.Sub(now) > renewBefore &&
		fingerprintNames(m.leaf.DNSNames, m.leaf.IPAddresses) == fingerprintNames(names.DNS, names.IPs) {
		if m.current == nil {
			m.current = &tls.Certificate{Certificate: [][]byte{m.leaf.Raw}, PrivateKey: m.key, Leaf: m.leaf}
		}
		return false, nil
	}
	serial, err := newSerial()
	if err != nil {
		return false, err
	}
	end := now.Add(leafLife - 24*time.Hour)
	if end.After(m.ca.NotAfter) {
		end = m.ca.NotAfter
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Monitor de servidores"},
		NotBefore:    now.Add(-24 * time.Hour),
		NotAfter:     end,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     names.DNS,
		IPAddresses:  names.IPs,
	}
	der, err := x509.CreateCertificate(randReader, tmpl, m.ca, m.key.Public(), m.caKey)
	if err != nil {
		return false, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return false, err
	}
	if err := writePEM(m.dir, certFile, "CERTIFICATE", der); err != nil {
		return false, err
	}
	m.leaf = leaf
	m.current = &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: m.key, Leaf: leaf}
	return true, nil
}

// GetCertificate serves the current certificate.
func (m *Manager) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.current, nil
}

// Pin identifies the key of the panel, in the form curl expects.
func (m *Manager) Pin() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.leaf == nil {
		return ""
	}
	sum := sha256.Sum256(m.leaf.RawSubjectPublicKeyInfo)
	return "sha256//" + base64.StdEncoding.EncodeToString(sum[:])
}

// Fingerprint of the authority, as browsers show it.
func (m *Manager) Fingerprint() string {
	sum := sha256.Sum256(m.ca.Raw)
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}

// CAPEM is the authority certificate, which is not secret.
func (m *Manager) CAPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: m.ca.Raw})
}

func newSerial() (*big.Int, error) {
	return rand.Int(randReader, new(big.Int).Lsh(big.NewInt(1), 127))
}

func newKey(dir, name string) (crypto.Signer, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), randReader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return key, writePEM(dir, name, "PRIVATE KEY", der)
}

// writePEM replaces the file at once, readable only by its owner.
func writePEM(dir, name, kind string, der []byte) error {
	f, err := os.CreateTemp(dir, name+".*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = errors.Join(f.Chmod(0o600), pem.Encode(f, &pem.Block{Type: kind, Bytes: der}), f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

func readPEM(dir, name string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%s: arquivo inválido", name)
	}
	return block.Bytes, nil
}

func readCert(dir, name string) (*x509.Certificate, error) {
	der, err := readPEM(dir, name)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}

// readKey never replaces a lost key: the agents and the browsers trust it.
func readKey(dir, name string) (crypto.Signer, error) {
	der, err := readPEM(dir, name)
	if err != nil {
		return nil, fmt.Errorf("chave %s: %w (restaure o backup, ou apague %s para criar um certificado novo)", name, err, CAFile)
	}
	key, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, fmt.Errorf("chave %s: %w", name, err)
	}
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("chave %s: tipo não suportado", name)
	}
	return signer, nil
}
