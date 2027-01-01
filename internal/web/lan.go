package web

import (
	"cmp"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/skeletalknight/caio/internal/config"
)

// LAN are settings for trying the page on a phone in the same network, without a name or a server. The certificate is
// signed by nobody, so the browser warns, and notifications do not work. It still keeps others in the network from reading
// along.
func LAN() (config.Web, error) {
	ip, err := address()
	if err != nil {
		return config.Web{}, err
	}
	w := config.Web{Listen: net.JoinHostPort(ip.String(), "7433"), Cert: filepath.Join(dir(), "lan.crt"), Key: filepath.Join(dir(), "lan.key")}
	w.URL = "https://" + w.Listen
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return w, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return w, err
	}
	now := time.Now()
	template := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "caio " + ip.String()}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(0, 0, 30),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true, IPAddresses: []net.IP{ip}}
	cert, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		return w, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return w, err
	}
	if err := config.WriteFile(w.Key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})); err != nil {
		return w, err
	}
	return w, config.WriteFile(w.Cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}))
}

// address finds the private address of this machine in the network it is in. Virtual networks, such as those of a proxy or
// VPN, are of no use to a phone.
func address() (net.IP, error) {
	list, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(list, func(a, b net.Interface) int { return cmp.Compare(a.Name, b.Name) }) // en0 is the Wi-Fi of a Mac
	for _, i := range list {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || !strings.HasPrefix(i.Name, "e") && !strings.HasPrefix(i.Name, "w") {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				return n.IP.To4(), nil
			}
		}
	}
	return nil, errors.New("this computer is in no local network")
}
