package dbstudio

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"decora/internal/databases"
)

// friendlyConnectionError converts raw driver/network errors into simple,
// actionable messages. It never includes the password.
func friendlyConnectionError(err error, creds databases.Credentials) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if creds.Password != "" {
		msg = strings.ReplaceAll(msg, strings.ToLower(creds.Password), "[redacted]")
	}
	endpoint := netEndpoint(creds)
	switch {
	case errors.Is(err, context.DeadlineExceeded) || strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded"):
		return fmt.Errorf("Connection timed out reaching %s. Check the host, port and firewall, then try again.", endpoint)
	case strings.Contains(msg, "connection refused"):
		return fmt.Errorf("Could not reach the database at %s — the server refused the connection. Check the host, port and that the database service is running.", endpoint)
	case strings.Contains(msg, "no such host") || strings.Contains(msg, "name resolution") || strings.Contains(msg, "server misbehaving") || strings.Contains(msg, "lookup "):
		return fmt.Errorf("The database host “%s” could not be found. Check the server address for typos.", creds.Host)
	case strings.Contains(msg, "password authentication failed") || strings.Contains(msg, "access denied") ||
		strings.Contains(msg, "authentication failed") || strings.Contains(msg, "invalid password") ||
		strings.Contains(msg, "28000") || strings.Contains(msg, "28p01") || strings.Contains(msg, "1045"):
		return fmt.Errorf("The database server rejected the username or password. Check the credentials and try again.")
	case strings.Contains(msg, "unknown database") || (strings.Contains(msg, "database") && strings.Contains(msg, "does not exist")) ||
		strings.Contains(msg, "3d000"):
		return fmt.Errorf("The database “%s” was not found on this server, or this user cannot access it.", creds.DatabaseName)
	case strings.Contains(msg, "tls") || strings.Contains(msg, "ssl") || strings.Contains(msg, "certificate") || strings.Contains(msg, "x509"):
		return fmt.Errorf("The secure TLS connection failed. Check the server certificate and SSL settings.")
	case strings.Contains(msg, "ssh") || strings.Contains(msg, "handshake") || strings.Contains(msg, "unable to authenticate") || strings.Contains(msg, "publickey") || strings.Contains(msg, "host key"):
		return fmt.Errorf("The SSH tunnel through the saved server could not be opened. Check the server connection and try again.")
	case strings.Contains(msg, "permission denied"):
		return fmt.Errorf("Permission denied while opening the database file or connecting. Check ownership and permissions.")
	case strings.Contains(msg, "not supported") || strings.Contains(msg, "unsupported"):
		return fmt.Errorf("This database engine is not supported by Decora.")
	default:
		clean := strings.ReplaceAll(err.Error(), creds.Password, "[redacted]")
		if creds.Password == "" {
			clean = err.Error()
		}
		return fmt.Errorf("Could not connect to the database: %s", clean)
	}
}

func netEndpoint(creds databases.Credentials) string {
	if creds.Engine == "sqlite" {
		return creds.FilePath
	}
	return fmt.Sprintf("%s:%d", creds.Host, creds.Port)
}
