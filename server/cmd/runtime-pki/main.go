// runtime-pki issues and renews certificates for the private Compose runtime.
package main

import (
	"log"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	store := certificateStore{
		authority:     "/pki/authority/ca.pem",
		goCA:          "/pki/client/ca.crt",
		pythonCA:      "/pki/python/ca.crt",
		mediaCA:       "/pki/media/ca.crt",
		mediaClient:   "/pki/media/controller.pem",
		client:        "/pki/client/client.pem",
		server:        "/pki/python/server.pem",
		probe:         "/pki/python/probe.pem",
		controlServer: "/pki/client/control-server.pem",
		controlClient: "/pki/python/control-client.pem",
		serviceUID:    10001,
	}
	if len(os.Args) == 2 && os.Args[1] == "check" {
		if err := store.check(time.Now()); err != nil {
			log.Fatal(err)
		}
		return
	}

	if len(os.Args) != 1 {
		log.Fatal("usage: runtime-pki [check]")
	}
	lock, err := os.OpenFile(filepath.Join(filepath.Dir(store.authority), "issuer.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		log.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		log.Fatalf("lock runtime CA volume: %v", err)
	}
	if err := store.reconcile(time.Now()); err != nil {
		log.Fatal(err)
	}

	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for now := range ticker.C {
		if err := store.reconcile(now); err != nil {
			log.Printf("renew runtime TLS certificates: %v", err)
		}
	}
}
