// Package tlsauth generates a local certificate authority and a server
// certificate so the app can be served over HTTPS on the LAN. HTTPS is required
// for browser APIs that need a secure context (camera selfies on phones).
//
// The CA is persisted so players only have to trust it once; leaf certificates
// are regenerated on each start from the persisted CA.
package tlsauth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Manager holds the loaded CA and the current server certificate.
type Manager struct {
	caPEM []byte
	leaf  tls.Certificate
}

var current *Manager

// Current returns the manager created by the last Load, if any.
func Current() *Manager { return current }

// Hosts describes the names/IPs the server certificate must be valid for.
type Hosts struct {
	DNSNames    []string
	IPAddresses []net.IP
}

// Load ensures a CA exists under dir/tls, regenerates a leaf certificate for
// the given hosts and returns a manager.
func Load(dir string, hosts Hosts) (*Manager, error) {
	tlsDir := filepath.Join(dir, "tls")
	if err := os.MkdirAll(tlsDir, 0o700); err != nil {
		return nil, fmt.Errorf("create tls dir: %w", err)
	}

	caCert, caKey, caPEM, err := loadOrCreateCA(tlsDir)
	if err != nil {
		return nil, err
	}

	leaf, err := issueLeaf(caCert, caKey, hosts)
	if err != nil {
		return nil, err
	}

	m := &Manager{caPEM: caPEM, leaf: leaf}
	current = m
	return m, nil
}

// Certificate returns the server certificate for tls.Config.
func (m *Manager) Certificate() tls.Certificate { return m.leaf }

// CAPEM returns the CA certificate in PEM form (for the download endpoint).
func (m *Manager) CAPEM() []byte { return m.caPEM }

// WriteCA writes the local CA certificate as a downloadable file. It reports
// false when no CA is loaded (e.g. plain-HTTP mode). This is the single source
// of the download headers for both the router route and the CA helper server.
func WriteCA(w http.ResponseWriter) bool {
	m := Current()
	if m == nil {
		return false
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="myquiz-ca.crt"`)
	_, _ = w.Write(m.CAPEM())
	return true
}

func loadOrCreateCA(dir string) (*x509.Certificate, *ecdsa.PrivateKey, []byte, error) {
	certPath := filepath.Join(dir, "ca.crt")
	keyPath := filepath.Join(dir, "ca.key")

	if certPEM, err := os.ReadFile(certPath); err == nil {
		if keyPEM, err := os.ReadFile(keyPath); err == nil {
			cert, key, err := parseCA(certPEM, keyPEM)
			// Reuse only a still-valid pair whose key actually matches the
			// certificate, otherwise regenerating is the only safe choice.
			if err == nil && time.Now().Before(cert.NotAfter) && keyMatchesCert(cert, key) {
				return cert, key, certPEM, nil
			}
		}
	}

	cert, key, certPEM, keyPEM, err := generateCA()
	if err != nil {
		return nil, nil, nil, err
	}
	// Publish both files atomically so an interrupted first run cannot leave a
	// certificate without its matching key.
	if err := writeFileAtomic(certPath, certPEM); err != nil {
		return nil, nil, nil, err
	}
	if err := writeFileAtomic(keyPath, keyPEM); err != nil {
		return nil, nil, nil, err
	}
	return cert, key, certPEM, nil
}

// keyMatchesCert reports whether the private key corresponds to the
// certificate's public key.
func keyMatchesCert(cert *x509.Certificate, key *ecdsa.PrivateKey) bool {
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	return ok && pub.Equal(&key.PublicKey)
}

// writeFileAtomic writes data to path via a temp file and rename.
func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func parseCA(certPEM, keyPEM []byte) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	certBlock, _ := pem.Decode(certPEM)
	if certBlock == nil {
		return nil, nil, fmt.Errorf("decode CA cert")
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, nil, err
	}

	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, nil, fmt.Errorf("decode CA key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, nil, fmt.Errorf("unexpected CA key type")
	}
	return cert, key, nil
}

func generateCA() (*x509.Certificate, *ecdsa.PrivateKey, []byte, []byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "myquiz local CA", Organization: []string{"myquiz"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	return cert, key, certPEM, keyPEM, nil
}

func issueLeaf(ca *x509.Certificate, caKey *ecdsa.PrivateKey, hosts Hosts) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	cn := "myquiz"
	if len(hosts.DNSNames) > 0 {
		cn = hosts.DNSNames[0]
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: cn, Organization: []string{"myquiz"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(2, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     hosts.DNSNames,
		IPAddresses:  hosts.IPAddresses,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca, &key.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, nil
}

func serial() *big.Int {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return big.NewInt(time.Now().UnixNano())
	}
	return n
}
