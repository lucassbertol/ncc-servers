package certs

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)

func names() NameSet {
	return NameSet{DNS: []string{"localhost", "painel"}, IPs: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("192.168.0.10")}}
}

func open(t *testing.T, dir string, n NameSet, now time.Time) *Manager {
	t.Helper()
	m, err := Open(dir, n, now, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func leaf(t *testing.T, m *Manager) *x509.Certificate {
	t.Helper()
	c, err := m.GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func roots(t *testing.T, m *Manager) *x509.CertPool {
	t.Helper()
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(m.CAPEM()) {
		t.Fatal("bad CA PEM")
	}
	return pool
}

func verify(t *testing.T, m *Manager, c *x509.Certificate, name string, now time.Time) error {
	t.Helper()
	_, err := c.Verify(x509.VerifyOptions{Roots: roots(t, m), DNSName: name, CurrentTime: now})
	return err
}

func TestCreatedCertificateIsTrusted(t *testing.T) {
	dir := t.TempDir()
	m := open(t, dir, names(), t0)
	c := leaf(t, m)
	for _, name := range []string{"localhost", "painel", "127.0.0.1", "192.168.0.10"} {
		if err := verify(t, m, c, name, t0); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := verify(t, m, c, "192.168.0.11", t0); err == nil {
		t.Error("address not in the certificate accepted")
	}
	sum := sha256.Sum256(c.RawSubjectPublicKeyInfo)
	if want := "sha256//" + base64.StdEncoding.EncodeToString(sum[:]); m.Pin() != want {
		t.Errorf("pin = %s, want %s", m.Pin(), want)
	}
	if f := m.Fingerprint(); len(f) != 95 || strings.Count(f, ":") != 31 {
		t.Errorf("fingerprint = %q", f)
	}
	if life := c.NotAfter.Sub(t0); life > 398*24*time.Hour || life < 390*24*time.Hour {
		t.Errorf("leaf lives %v", life)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(files) != 4 {
		t.Fatalf("files = %v", files)
	}
	for _, f := range files {
		if info, _ := os.Stat(f); info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v", f, info.Mode())
		}
	}
}

func TestReopenKeepsEverything(t *testing.T) {
	dir := t.TempDir()
	a := open(t, dir, names(), t0)
	first := leaf(t, a)
	b := open(t, dir, names(), t0.Add(time.Hour))
	if a.Pin() != b.Pin() || a.Fingerprint() != b.Fingerprint() || !bytes.Equal(first.Raw, leaf(t, b).Raw) {
		t.Fatal("reopening must change nothing")
	}
	loaded, err := Load(dir)
	if err != nil || loaded.Pin() != a.Pin() || loaded.Fingerprint() != a.Fingerprint() {
		t.Fatal(err)
	}
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("Load must not create anything")
	}
}

func TestReissue(t *testing.T) {
	dir := t.TempDir()
	m := open(t, dir, names(), t0)
	pin, fingerprint, first := m.Pin(), m.Fingerprint(), leaf(t, m)

	if changed, err := m.Refresh(names(), t0.Add(24*time.Hour)); err != nil || changed {
		t.Fatal("nothing changed:", changed, err)
	}
	moved := names()
	moved.IPs = []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("10.1.2.3")}
	if changed, err := m.Refresh(moved, t0.Add(48*time.Hour)); err != nil || !changed {
		t.Fatal("new address:", changed, err)
	}
	if err := verify(t, m, leaf(t, m), "10.1.2.3", t0.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	late := first.NotAfter.Add(-29 * 24 * time.Hour)
	before := leaf(t, m)
	if changed, err := m.Refresh(moved, late.Add(48*time.Hour)); err != nil || !changed || !leaf(t, m).NotAfter.After(before.NotAfter) {
		t.Fatal("near expiry:", changed, err)
	}
	if m.Pin() != pin || m.Fingerprint() != fingerprint {
		t.Fatal("key and authority must stay")
	}
	if !bytes.Equal(leaf(t, open(t, dir, moved, late.Add(49*time.Hour))).Raw, leaf(t, m).Raw) {
		t.Fatal("the reissued certificate must be saved")
	}
}

// A leaked authority key must not be able to vouch for sites of the internet.
func TestAuthorityIsConstrained(t *testing.T) {
	m := open(t, t.TempDir(), names(), t0)
	for _, forged := range []x509.Certificate{
		{DNSNames: []string{"bank.example.com"}},
		{IPAddresses: []net.IP{net.ParseIP("8.8.8.8")}},
	} {
		forged.SerialNumber = big.NewInt(99)
		forged.Subject = pkix.Name{CommonName: "forged"}
		forged.NotBefore, forged.NotAfter = t0.Add(-time.Hour), t0.Add(time.Hour)
		forged.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		der, err := x509.CreateCertificate(randReader, &forged, m.ca, m.key.Public(), m.caKey)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := x509.ParseCertificate(der)
		if _, err := c.Verify(x509.VerifyOptions{Roots: roots(t, m), CurrentTime: t0}); err == nil {
			t.Errorf("%v %v accepted", forged.DNSNames, forged.IPAddresses)
		}
	}
}

func TestNamesOutsideTheAuthority(t *testing.T) {
	first := names()
	first.IPs = append(first.IPs, net.ParseIP("203.0.113.5")) // public, but present at creation
	dir := t.TempDir()
	m := open(t, dir, first, t0)
	if err := verify(t, m, leaf(t, m), "203.0.113.5", t0); err != nil {
		t.Fatal(err)
	}
	later := names()
	later.IPs = append(later.IPs, net.ParseIP("198.51.100.7"), net.ParseIP("172.20.0.4"))
	later.DNS = append(later.DNS, "other.example.com")
	var logged []string
	m2, err := Open(dir, later, t0.Add(time.Hour), func(f string, a ...any) { logged = append(logged, f) })
	if err != nil {
		t.Fatal(err)
	}
	c := leaf(t, m2)
	if err := verify(t, m2, c, "172.20.0.4", t0.Add(time.Hour)); err != nil {
		t.Error("private address:", err)
	}
	if slices.Contains(c.DNSNames, "other.example.com") || len(c.IPAddresses) != 3 {
		t.Errorf("names = %v %v", c.DNSNames, c.IPAddresses)
	}
	if len(logged) == 0 {
		t.Error("left out names must be logged")
	}
}

func TestMissingKeyIsAnError(t *testing.T) {
	for _, name := range []string{"server.key", "ca.key"} {
		dir := t.TempDir()
		open(t, dir, names(), t0)
		os.Remove(filepath.Join(dir, name))
		if _, err := Open(dir, names(), t0, t.Logf); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s missing: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			t.Errorf("%s was silently recreated", name)
		}
	}
}

func TestInterruptedCreationStartsOver(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.key"), []byte("half"), 0o600)
	open(t, dir, names(), t0)
}

func TestLocalNames(t *testing.T) {
	n := LocalNames("https://monitor.lan:8443")
	if !slices.Contains(n.DNS, "localhost") || !slices.Contains(n.DNS, "monitor.lan") {
		t.Errorf("dns = %v", n.DNS)
	}
	if !slices.ContainsFunc(n.IPs, func(ip net.IP) bool { return ip.Equal(net.ParseIP("127.0.0.1")) }) {
		t.Errorf("ips = %v", n.IPs)
	}
	n = LocalNames("https://192.168.9.9:8443")
	if !slices.ContainsFunc(n.IPs, func(ip net.IP) bool { return ip.Equal(net.ParseIP("192.168.9.9")) }) {
		t.Errorf("public url address missing: %v", n.IPs)
	}
}
