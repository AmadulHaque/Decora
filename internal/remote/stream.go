package remote

import (
	"bufio"
	"context"
	"io"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

// RunStream executes a script over SSH and calls onLine for each output line as
// it arrives. It returns the combined output and exit code. A non-zero exit is
// not treated as a transport error.
func (s *Service) RunStream(ctx context.Context, serverID, script string, onLine func(string)) (string, int, error) {
	if onLine == nil {
		onLine = func(string) {}
	}
	client, err := s.dial(ctx, serverID)
	if err != nil {
		return "", -1, err
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return "", -1, err
	}
	defer session.Close()

	stdout, err := session.StdoutPipe()
	if err != nil {
		return "", -1, err
	}
	stderr, err := session.StderrPipe()
	if err != nil {
		return "", -1, err
	}
	if err := session.Start(script); err != nil {
		return "", -1, err
	}

	var mu sync.Mutex
	var out strings.Builder
	var wg sync.WaitGroup
	scan := func(reader io.Reader) {
		defer wg.Done()
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			mu.Lock()
			out.WriteString(line)
			out.WriteString("\n")
			mu.Unlock()
			onLine(line)
		}
	}
	wg.Add(2)
	go scan(stdout)
	go scan(stderr)
	wg.Wait()

	waitErr := session.Wait()
	code := 0
	if waitErr != nil {
		var exitErr *ssh.ExitError
		if exitCodeError(waitErr, &exitErr) {
			code = exitErr.ExitStatus()
		} else {
			return out.String(), -1, waitErr
		}
	}
	return out.String(), code, nil
}

func exitCodeError(err error, target **ssh.ExitError) bool {
	if e, ok := err.(*ssh.ExitError); ok {
		*target = e
		return true
	}
	return false
}
