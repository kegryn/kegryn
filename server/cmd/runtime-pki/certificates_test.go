package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testStore(t *testing.T) certificateStore {
	dir := t.TempDir()
	return certificateStore{
		authority:     filepath.Join(dir, "ca.pem"),
		goCA:          filepath.Join(dir, "client-ca.crt"),
		pythonCA:      filepath.Join(dir, "python-ca.crt"),
		mediaCA:       filepath.Join(dir, "media-ca.crt"),
		mediaClient:   filepath.Join(dir, "controller.pem"),
		client:        filepath.Join(dir, "client.pem"),
		server:        filepath.Join(dir, "server.pem"),
		probe:         filepath.Join(dir, "probe.pem"),
		controlServer: filepath.Join(dir, "control-server.pem"),
		controlClient: filepath.Join(dir, "control-client.pem"),
		serviceUID:    -1,
	}
}
func TestCertificateLifecycle(t *testing.T) {
	store := testStore(t)
	now := time.Now()
	if err := store.check(now); err == nil {
		t.Fatal("empty store reported ready")
	}
	reconcile := func(at time.Time) {
		t.Helper()
		if err := store.reconcile(at); err != nil {
			t.Fatal(err)
		}
		if err := store.check(at); err != nil {
			t.Fatal(err)
		}
	}

	reconcile(now)
	ca, err := readPair(store.authority)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := readPair(store.server)
	if err != nil {
		t.Fatal(err)
	}
	reconcile(now.Add(time.Hour))
	unchanged, err := readPair(store.server)
	if err != nil {
		t.Fatal(err)
	}
	if !leaf.Leaf.Equal(unchanged.Leaf) {
		t.Fatal("restart unexpectedly replaced an active certificate")
	}

	reconcile(now.Add(leafLifetime - leafRenewal + time.Hour))
	renewed, err := readPair(store.server)
	if err != nil {
		t.Fatal(err)
	}
	if !renewed.Leaf.NotAfter.After(leaf.Leaf.NotAfter) || bytes.Equal(renewed.Leaf.RawSubjectPublicKeyInfo, leaf.Leaf.RawSubjectPublicKeyInfo) {
		t.Fatal("leaf renewal did not extend validity and rotate the leaf key")
	}

	rollover := ca.Leaf.NotAfter.Add(-caRenewal + time.Hour)
	reconcile(rollover)
	newCA, err := readPair(store.authority)
	if err != nil {
		t.Fatal(err)
	}
	if !newCA.Leaf.NotAfter.After(ca.Leaf.NotAfter) || !bytes.Equal(newCA.Leaf.RawSubjectPublicKeyInfo, ca.Leaf.RawSubjectPublicKeyInfo) {
		t.Fatal("CA renewal did not extend validity under its existing key")
	}
	for _, id := range store.identities() {
		if _, err := verifyIdentity(id, ca.Leaf, rollover); err != nil {
			t.Fatalf("previous CA stopped trusting %s during rollover: %v", id.name, err)
		}
	}

	if err := os.Remove(store.authority); err != nil {
		t.Fatal(err)
	}
	if err := store.reconcile(rollover); err == nil {
		t.Fatal("recreated a lost CA over existing identities")
	}
}
