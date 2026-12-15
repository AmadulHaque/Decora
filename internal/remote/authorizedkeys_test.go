package remote

import "testing"

const testKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIK test@daystack"

func TestAppendAuthorizedKeyIsIdempotent(t *testing.T) {
	content := "# managed by hand\nssh-rsa AAAAB3 other@host\n"
	updated, changed := appendAuthorizedKey(content, testKey)
	if !changed {
		t.Fatal("expected the key to be appended")
	}
	want := content + testKey + "\n"
	if updated != want {
		t.Fatalf("append = %q, want %q", updated, want)
	}
	again, changed := appendAuthorizedKey(updated, testKey)
	if changed {
		t.Fatal("re-append should be a no-op")
	}
	if again != updated {
		t.Fatalf("re-append changed content: %q", again)
	}
}

func TestAppendAuthorizedKeyAddsNewline(t *testing.T) {
	updated, changed := appendAuthorizedKey("ssh-rsa AAAAB3 other@host", testKey)
	if !changed {
		t.Fatal("expected append")
	}
	want := "ssh-rsa AAAAB3 other@host\n" + testKey + "\n"
	if updated != want {
		t.Fatalf("append = %q, want %q", updated, want)
	}
}

func TestRemoveAuthorizedKeyOnlyRemovesExactLine(t *testing.T) {
	content := "# keep me\nssh-rsa AAAAB3 other@host\n" + testKey + "\nssh-ed25519 AAAAC3 extra@host\n"
	updated, changed := removeAuthorizedKey(content, testKey)
	if !changed {
		t.Fatal("expected removal")
	}
	want := "# keep me\nssh-rsa AAAAB3 other@host\nssh-ed25519 AAAAC3 extra@host\n"
	if updated != want {
		t.Fatalf("remove = %q, want %q", updated, want)
	}
}

func TestRemoveAuthorizedKeyMissingIsNoop(t *testing.T) {
	content := "ssh-rsa AAAAB3 other@host\n"
	updated, changed := removeAuthorizedKey(content, testKey)
	if changed {
		t.Fatal("did not expect a change")
	}
	if updated != content {
		t.Fatalf("content changed: %q", updated)
	}
}

func TestAppendThenRemoveRoundTrip(t *testing.T) {
	original := "# comment\nssh-rsa AAAAB3 other@host\n"
	added, _ := appendAuthorizedKey(original, testKey)
	removed, changed := removeAuthorizedKey(added, testKey)
	if !changed {
		t.Fatal("expected removal")
	}
	if removed != original {
		t.Fatalf("round trip = %q, want %q", removed, original)
	}
}
