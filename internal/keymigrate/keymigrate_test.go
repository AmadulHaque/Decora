package keymigrate

import (
	"errors"
	"strings"
	"testing"
)

type fakeStore struct {
	values   map[string]string
	getErr   error
	setErr   error
	mutateOn string
}

func newFakeStore() *fakeStore { return &fakeStore{values: map[string]string{}} }

func key(service, user string) string { return service + "/" + user }

func (f *fakeStore) Set(service, user, secret string) error {
	if f.setErr != nil {
		return f.setErr
	}
	value := secret
	if f.mutateOn == "set" {
		value += "-changed"
	}
	f.values[key(service, user)] = value
	return nil
}

func (f *fakeStore) Get(service, user string) (string, error) {
	if f.getErr != nil {
		return "", f.getErr
	}
	value, ok := f.values[key(service, user)]
	if !ok {
		return "", errors.New("not found")
	}
	if f.mutateOn == "get-new" && service == "decora.servers" {
		return value + "-changed", nil
	}
	return value, nil
}

func (f *fakeStore) Delete(service, user string) error {
	delete(f.values, key(service, user))
	return nil
}

func TestEnsureMigratesOldToNewWithoutDeletingOld(t *testing.T) {
	store := newFakeStore()
	store.values[key("daystack.servers", "server:1:password")] = "secret"

	value, found, err := Ensure(store, "daystack.servers", "decora.servers", "server:1:password")
	if err != nil || !found || value != "secret" {
		t.Fatalf("Ensure = %q, found=%v, err=%v", value, found, err)
	}
	if got := store.values[key("decora.servers", "server:1:password")]; got != "secret" {
		t.Fatalf("new entry = %q", got)
	}
	if got := store.values[key("daystack.servers", "server:1:password")]; got != "secret" {
		t.Fatalf("legacy entry was removed or changed: %q", got)
	}

	// Idempotent: new value wins and old is not read again.
	store.values[key("daystack.servers", "server:1:password")] = "changed-old"
	value, found, err = Ensure(store, "daystack.servers", "decora.servers", "server:1:password")
	if err != nil || !found || value != "secret" {
		t.Fatalf("second Ensure = %q, found=%v, err=%v", value, found, err)
	}
}

func TestEnsureMissingReturnsNotFound(t *testing.T) {
	value, found, err := Ensure(newFakeStore(), "daystack.servers", "decora.servers", "missing")
	if err != nil || found || value != "" {
		t.Fatalf("Ensure = %q, found=%v, err=%v", value, found, err)
	}
}

func TestEnsureFailsClosedOnReadDenied(t *testing.T) {
	store := newFakeStore()
	store.getErr = errors.New("keychain access denied")
	store.values[key("daystack.servers", "account")] = "secret"

	_, found, err := Ensure(store, "daystack.servers", "decora.servers", "account")
	if err == nil || found {
		t.Fatalf("expected fail-closed error, got found=%v err=%v", found, err)
	}
	if !strings.Contains(err.Error(), "denied") {
		t.Fatalf("error is not clear: %v", err)
	}
	if _, ok := store.values[key("decora.servers", "account")]; ok {
		t.Fatal("secret was written despite denied access")
	}
}

func TestEnsureFailsClosedOnWriteDenied(t *testing.T) {
	store := newFakeStore()
	store.values[key("daystack.servers", "account")] = "secret"
	store.setErr = errors.New("keychain unlocked? no")

	_, found, err := Ensure(store, "daystack.servers", "decora.servers", "account")
	if err == nil || found {
		t.Fatalf("expected fail-closed error, got found=%v err=%v", found, err)
	}
	if !strings.Contains(err.Error(), "migrate credential") {
		t.Fatalf("error is not clear: %v", err)
	}
}

func TestEnsureFailsClosedOnVerificationMismatch(t *testing.T) {
	store := newFakeStore()
	store.values[key("daystack.servers", "account")] = "secret"
	store.mutateOn = "set"

	_, found, err := Ensure(store, "daystack.servers", "decora.servers", "account")
	if err == nil || found {
		t.Fatalf("expected verification error, got found=%v err=%v", found, err)
	}
	if !strings.Contains(err.Error(), "verify") {
		t.Fatalf("error is not clear: %v", err)
	}
}
