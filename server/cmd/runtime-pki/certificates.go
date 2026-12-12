package main

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

const (
	leafLifetime = 90 * 24 * time.Hour
	leafRenewal  = 30 * 24 * time.Hour
	caRenewal    = 120 * 24 * time.Hour
)

type certificateStore struct {
	authority, goCA, pythonCA, mediaCA        string
	client, server, probe                     string
	controlServer, controlClient, mediaClient string
	serviceUID                                int
}

type identity struct {
	path, name, dns string
	usage           x509.ExtKeyUsage
}

func (s certificateStore) identities() [6]identity {
	return [6]identity{
		{path: s.mediaClient, name: "Kegryn media controller", usage: x509.ExtKeyUsageClientAuth},
		{path: s.controlServer, name: "Kegryn Go control plane", dns: "server", usage: x509.ExtKeyUsageServerAuth},
		{path: s.controlClient, name: "Kegryn Python control client", usage: x509.ExtKeyUsageClientAuth},
		{path: s.client, name: "Kegryn Go runtime client", usage: x509.ExtKeyUsageClientAuth},
		{path: s.server, name: "Kegryn Python runtime", dns: "runtime", usage: x509.ExtKeyUsageServerAuth},
		{path: s.probe, name: "Kegryn Python runtime probe", usage: x509.ExtKeyUsageClientAuth},
	}
}

func (s certificateStore) reconcile(now time.Time) error {
	ca, err := s.reconcileCA(now)
	if err != nil {
		return fmt.Errorf("initialize runtime CA: %w", err)
	}
	signer, ok := ca.PrivateKey.(crypto.Signer)
	if !ok {
		return errors.New("invalid runtime CA signing key")
	}
	for _, id := range s.identities() {
		cert, err := verifyIdentity(id, ca.Leaf, now)
		if err == nil && cert.NotAfter.After(now.Add(leafRenewal)) {
			continue
		}
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return err
		}
		template := &x509.Certificate{
			Subject:     pkix.Name{CommonName: id.name},
			NotBefore:   now.Add(-time.Minute),
			NotAfter:    now.Add(leafLifetime),
			KeyUsage:    x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{id.usage},
		}
		if id.dns != "" {
			template.DNSNames = []string{id.dns}
		}
		if err := issue(id.path, template, key, ca.Leaf, signer, 0400, s.serviceUID); err != nil {
			return fmt.Errorf("issue %s: %w", id.name, err)
		}
		log.Printf("issued %s certificate", id.name)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Leaf.Raw})
	for _, path := range []string{s.goCA, s.mediaCA, s.pythonCA} {
		if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, certPEM) {
			continue
		}
		if err := writeFile(path, certPEM, 0444, -1); err != nil {
			return fmt.Errorf("publish runtime CA: %w", err)
		}
	}
	return nil
}

func (s certificateStore) reconcileCA(now time.Time) (tls.Certificate, error) {
	var key *ecdsa.PrivateKey
	ca, err := readPair(s.authority)
	switch {
	case err == nil:
		if !ca.Leaf.IsCA || ca.Leaf.CheckSignatureFrom(ca.Leaf) != nil {
			return tls.Certificate{}, errors.New("invalid runtime CA certificate")
		}
		if now.Before(ca.Leaf.NotBefore) {
			return tls.Certificate{}, errors.New("runtime CA is not yet valid")
		}
		if ca.Leaf.NotAfter.After(now.Add(caRenewal)) {
			return ca, nil
		}
		var ok bool
		key, ok = ca.PrivateKey.(*ecdsa.PrivateKey)
		if !ok {
			return tls.Certificate{}, errors.New("invalid runtime CA key type")
		}
	case errors.Is(err, os.ErrNotExist):
		for _, path := range []string{s.goCA, s.mediaCA, s.pythonCA, s.client, s.server, s.probe, s.controlServer, s.controlClient, s.mediaClient} {
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				return tls.Certificate{}, fmt.Errorf("runtime CA is missing while checking %s", path)
			}
		}
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return tls.Certificate{}, err
		}
	default:
		return tls.Certificate{}, err
	}
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "Kegryn Runtime CA"},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.AddDate(10, 0, 0),
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	if err := issue(s.authority, template, key, template, key, 0400, -1); err != nil {
		return tls.Certificate{}, err
	}
	log.Print("issued runtime CA certificate")
	return readPair(s.authority)
}

func (s certificateStore) check(now time.Time) error {
	ca, err := readPair(s.authority)
	if err != nil {
		return err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Leaf.Raw})
	for _, path := range []string{s.goCA, s.mediaCA, s.pythonCA} {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(data, certPEM) {
			return fmt.Errorf("runtime CA has not been published to %s", path)
		}
	}
	for _, id := range s.identities() {
		if _, err := verifyIdentity(id, ca.Leaf, now); err != nil {
			return fmt.Errorf("verify %s: %w", id.name, err)
		}
	}
	return nil
}

func verifyIdentity(id identity, ca *x509.Certificate, now time.Time) (*x509.Certificate, error) {
	pair, err := readPair(id.path)
	if err != nil {
		return nil, err
	}
	leaf := pair.Leaf
	if leaf.IsCA || leaf.Subject.CommonName != id.name ||
		len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != id.usage {
		return nil, errors.New("unexpected certificate identity or purpose")
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	_, err = leaf.Verify(x509.VerifyOptions{
		Roots: roots, DNSName: id.dns, CurrentTime: now,
		KeyUsages: []x509.ExtKeyUsage{id.usage},
	})
	return leaf, err
}

func readPair(path string) (tls.Certificate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(data, data)
}

func issue(path string, template *x509.Certificate, key *ecdsa.PrivateKey, issuer *x509.Certificate, signer crypto.Signer, mode os.FileMode, uid int) error {
	cert, err := x509.CreateCertificate(rand.Reader, template, issuer, &key.PublicKey, signer)
	if err != nil {
		return err
	}
	privateKey, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})
	data = append(data, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKey})...)
	return writeFile(path, data, mode, uid)
}

func writeFile(path string, data []byte, mode os.FileMode, uid int) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".runtime-pki-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := func() error {
		if _, err := file.Write(data); err != nil {
			return err
		}
		if err := file.Chmod(mode); err != nil {
			return err
		}
		if uid >= 0 {
			if err := file.Chown(uid, uid); err != nil {
				return err
			}
		}
		return file.Sync()
	}()
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
