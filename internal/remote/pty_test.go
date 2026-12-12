package remote

import (
	"strings"
	"sync"
	"testing"
	"time"
)

type ptyBuffer struct {
	mu  sync.Mutex
	out strings.Builder
}

func (b *ptyBuffer) write(data []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.out.Write(data)
}

func (b *ptyBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.out.String()
}

func waitForOutput(t *testing.T, buf *ptyBuffer, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(buf.String(), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("pty output %q does not contain %q", buf.String(), want)
}

func TestLocalPTYRoundTrip(t *testing.T) {
	buf := &ptyBuffer{}
	exited := make(chan int, 1)
	terminal, err := openLocalTerminal("/bin/sh", 80, 24, TerminalHandlers{
		Data: buf.write,
		Exit: func(code int, _ string) {
			select {
			case exited <- code:
			default:
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer terminal.Close()

	if err := terminal.Write([]byte("printf 'PTY_%s\\n' \"$((6*7))\"\n")); err != nil {
		t.Fatal(err)
	}
	waitForOutput(t, buf, "PTY_42")

	if err := terminal.Resize(100, 30); err != nil {
		t.Fatalf("resize: %v", err)
	}
	if err := terminal.Write([]byte("exit\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-exited:
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("local shell did not exit")
	}
}

func TestPtyWriteAfterClose(t *testing.T) {
	terminal, err := openLocalTerminal("/bin/sh", 80, 24, TerminalHandlers{})
	if err != nil {
		t.Fatal(err)
	}
	if err := terminal.Close(); err != nil {
		t.Fatal(err)
	}
	if err := terminal.Write([]byte("echo nope\n")); err == nil {
		t.Fatal("write after close succeeded, want error")
	}
}
