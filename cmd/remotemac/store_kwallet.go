package main

import (
	"errors"

	"github.com/godbus/dbus/v5"
	E "github.com/sagernet/sing/common/exceptions"
)

// kwalletInterface is the D-Bus interface of the KWallet daemon; the service name
// only says which of its versions is running.
const kwalletInterface = "org.kde.KWallet"

// KWallet keeps passwords in its own wallet. Plasma's KWallet also offers
// org.freedesktop.secrets, but without the default collection alias that the
// Secret Service client (go-keyring) looks for, so its own API is used when the
// Secret Service does not answer.
const (
	kwalletApplication = "remotemac"
	kwalletFolder      = "remotemac"
	// kwalletDefault is the wallet Plasma opens at login when none is named.
	kwalletDefault = "kdewallet"
)

func kwalletObjects() [][2]string {
	return [][2]string{
		{"org.kde.kwalletd6", "/modules/kwalletd6"},
		{"org.kde.kwalletd5", "/modules/kwalletd5"},
	}
}

// kwalletSecrets stores connection passwords in KWallet.
type kwalletSecrets struct{}

func (kwalletSecrets) object() (dbus.BusObject, string, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil, "", E.Cause(err, "open the session bus")
	}
	for _, service := range kwalletObjects() {
		object := conn.Object(service[0], dbus.ObjectPath(service[1]))
		if err := object.Call(kwalletInterface+".networkWallet", 0).Err; err == nil {
			return object, service[0], nil
		}
	}
	return nil, "", E.New("KWallet is not running")
}

// open gets a handle to the default wallet; KWallet may ask for its password.
func kwalletOpen(object dbus.BusObject, service string) (int32, error) {
	var wallet string
	if err := object.Call(kwalletInterface+".networkWallet", 0).Store(&wallet); err != nil {
		return 0, E.Cause(err, "read the KWallet wallet name")
	}
	if wallet == "" {
		wallet = kwalletDefault
	}
	var handle int32
	if err := object.Call(kwalletInterface+".open", 0, wallet, int64(0), kwalletApplication).Store(&handle); err != nil {
		return 0, E.Cause(err, "open the KWallet wallet ", wallet)
	}
	if handle == 0 {
		return 0, E.New("KWallet did not open the wallet ", wallet)
	}
	return handle, nil
}

// kwalletResult is what KWallet's write and remove calls answer: 0 for done,
// a negative number for a refusal.
func kwalletResult(object dbus.BusObject, service, method string, args ...any) error {
	var result int32
	if err := object.Call(kwalletInterface+"."+method, 0, args...).Store(&result); err != nil {
		return err
	}
	if result != 0 {
		return E.New("KWallet answered ", result, " to ", method)
	}
	return nil
}

// kwalletClose lets go of the handle; the wallet stays open for other programs.
func kwalletClose(object dbus.BusObject, service string, handle int32) {
	_ = object.Call(kwalletInterface+".close", 0, handle, false, kwalletApplication).Err
}

func (kwalletSecrets) Get(id string) (string, error) {
	object, service, err := kwalletSecrets{}.object()
	if err != nil {
		return "", err
	}
	handle, err := kwalletOpen(object, service)
	if err != nil {
		return "", err
	}
	defer kwalletClose(object, service, handle)
	var found bool
	if err := object.Call(kwalletInterface+".hasEntry", 0, handle, kwalletFolder, id, kwalletApplication).Store(&found); err != nil {
		return "", E.Cause(err, "look up a KWallet entry")
	}
	if !found {
		return "", errNoSecret
	}
	var password string
	if err := object.Call(kwalletInterface+".readPassword", 0, handle, kwalletFolder, id, kwalletApplication).Store(&password); err != nil {
		return "", E.Cause(err, "read a KWallet entry")
	}
	return password, nil
}

func (kwalletSecrets) Set(id, password string) error {
	object, service, err := kwalletSecrets{}.object()
	if err != nil {
		return err
	}
	handle, err := kwalletOpen(object, service)
	if err != nil {
		return err
	}
	defer kwalletClose(object, service, handle)
	if err := kwalletResult(object, service, "writePassword", handle, kwalletFolder, id, password, kwalletApplication); err != nil {
		return E.Cause(err, "write a KWallet entry")
	}
	return nil
}

func (kwalletSecrets) Delete(id string) error {
	object, service, err := kwalletSecrets{}.object()
	if err != nil {
		return err
	}
	handle, err := kwalletOpen(object, service)
	if err != nil {
		return err
	}
	defer kwalletClose(object, service, handle)
	var found bool
	if err := object.Call(kwalletInterface+".hasEntry", 0, handle, kwalletFolder, id, kwalletApplication).Store(&found); err != nil {
		return E.Cause(err, "look up a KWallet entry")
	}
	if !found {
		return nil
	}
	if err := kwalletResult(object, service, "removeEntry", handle, kwalletFolder, id, kwalletApplication); err != nil {
		return E.Cause(err, "remove a KWallet entry")
	}
	return nil
}

// walletSecrets keeps connection passwords in the freedesktop Secret Service and
// falls back to KWallet where Plasma's implementation has no default collection.
type walletSecrets struct {
	service secretStore
	wallet  secretStore
}

func newWalletSecrets() walletSecrets {
	return walletSecrets{service: keyringSecrets{}, wallet: kwalletSecrets{}}
}

func (w walletSecrets) Get(id string) (string, error) {
	password, err := w.service.Get(id)
	if err == nil {
		return password, nil
	}
	walletPassword, walletErr := w.wallet.Get(id)
	if walletErr == nil {
		return walletPassword, nil
	}
	if errors.Is(walletErr, errNoSecret) && errors.Is(err, errNoSecret) {
		return "", errNoSecret
	}
	return "", err
}

func (w walletSecrets) Set(id, password string) error {
	err := w.service.Set(id, password)
	if err == nil {
		return nil
	}
	if walletErr := w.wallet.Set(id, password); walletErr != nil {
		return E.Errors(err, walletErr)
	}
	return nil
}

func (w walletSecrets) Delete(id string) error {
	err := w.service.Delete(id)
	if err == nil {
		return nil
	}
	if walletErr := w.wallet.Delete(id); walletErr != nil {
		return E.Errors(err, walletErr)
	}
	return nil
}
