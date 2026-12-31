package main

import (
	"errors"
	"testing"

	E "github.com/sagernet/sing/common/exceptions"
)

// fakeSecrets answers with fixed values, remembering what was written.
type fakeSecrets struct {
	password string
	getErr   error
	setErr   error
	delErr   error
	deleted  bool
}

func (f *fakeSecrets) Get(string) (string, error) {
	if f.getErr != nil {
		return "", f.getErr
	}
	return f.password, nil
}

func (f *fakeSecrets) Set(_, password string) error {
	if f.setErr != nil {
		return f.setErr
	}
	f.password = password
	return nil
}

func (f *fakeSecrets) Delete(string) error {
	f.deleted = true
	return f.delErr
}

var errRefused = E.New("refused")

func TestWalletFallsBackToKWallet(t *testing.T) {
	service := &fakeSecrets{getErr: errRefused, setErr: errRefused, delErr: errRefused}
	wallet := &fakeSecrets{password: "from-wallet", deleted: false}
	secrets := walletSecrets{service: service, wallet: wallet}
	if password, err := secrets.Get("mac"); err != nil || password != "from-wallet" {
		t.Fatalf("get: %q, %v", password, err)
	}
	if err := secrets.Set("mac", "written"); err != nil || wallet.password != "written" {
		t.Fatalf("set: %v, stored %q", err, wallet.password)
	}
	if err := secrets.Delete("mac"); err != nil || !wallet.deleted {
		t.Fatalf("delete: %v, deleted %v", err, wallet.deleted)
	}
}

func TestWalletKeepsTheSecretService(t *testing.T) {
	service := &fakeSecrets{password: "from-service"}
	wallet := &fakeSecrets{password: "from-wallet"}
	secrets := walletSecrets{service: service, wallet: wallet}
	if password, err := secrets.Get("mac"); err != nil || password != "from-service" {
		t.Fatalf("get: %q, %v", password, err)
	}
	if err := secrets.Set("mac", "written"); err != nil || service.password != "written" || wallet.password != "from-wallet" {
		t.Fatalf("set: %v, service %q wallet %q", err, service.password, wallet.password)
	}
}

func TestWalletReportsNoPassword(t *testing.T) {
	secrets := walletSecrets{
		service: &fakeSecrets{getErr: errNoSecret},
		wallet:  &fakeSecrets{getErr: errNoSecret},
	}
	if _, err := secrets.Get("mac"); !errors.Is(err, errNoSecret) {
		t.Fatalf("get: %v", err)
	}
}

func TestWalletReportsBothFailures(t *testing.T) {
	secrets := walletSecrets{
		service: &fakeSecrets{setErr: errRefused},
		wallet:  &fakeSecrets{setErr: errRefused},
	}
	if err := secrets.Set("mac", "pw"); err == nil {
		t.Fatal("a password both stores refused was not reported")
	}
}
