// Package secret keeps credentials (an email app password, a Notion token) in the OS keychain, never in
// the config file. An environment variable WILLY_<NAME> (upper case, dashes as underscores) overrides it.
//
//   - macOS: the login keychain, through `security`.
//   - Linux: the Secret Service (GNOME Keyring, KWallet), through `secret-tool`.
//   - Windows: the Credential Manager (generic credentials named willy:<name>).
package secret

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

const service = "willy"

// Names of the secrets willy uses.
const (
	EmailPassword = "email-password"
	NotionToken   = "notion-token"
)

// EnvName returns the environment variable that overrides a secret.
func EnvName(name string) string {
	return "WILLY_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
}

// Get returns a secret, or an error that says how to set it.
func Get(name string) (string, error) {
	if v := os.Getenv(EnvName(name)); v != "" {
		return v, nil
	}
	var out []byte
	var err error
	switch runtime.GOOS {
	case "darwin":
		out, err = exec.Command("security", "find-generic-password", "-s", service, "-a", name, "-w").Output()
	case "linux":
		out, err = exec.Command("secret-tool", "lookup", "service", service, "account", name).Output()
	case "windows":
		out, err = credRead(service + ":" + name)
	default:
		err = errors.New("no keychain support on this system")
	}
	v := strings.TrimRight(string(out), "\r\n")
	if err != nil || v == "" {
		return "", fmt.Errorf("secret %q is not set: run `willy secret set %s` (or set %s)", name, name, EnvName(name))
	}
	return v, nil
}

// Set stores a secret.
func Set(name, value string) error {
	switch runtime.GOOS {
	case "darwin":
		// -U updates an existing item. The value is passed as an argument, which `security` requires;
		// it is visible to this user's processes for the moment the command runs.
		return run(exec.Command("security", "add-generic-password", "-U", "-s", service, "-a", name, "-l", "willy "+name, "-w", value))
	case "linux":
		cmd := exec.Command("secret-tool", "store", "--label", "willy "+name, "service", service, "account", name)
		cmd.Stdin = strings.NewReader(value)
		return run(cmd)
	case "windows":
		return credWrite(service+":"+name, "willy "+name, []byte(value))
	default:
		return fmt.Errorf("no keychain support on %s yet: set the %s environment variable instead", runtime.GOOS, EnvName(name))
	}
}

// Delete removes a secret.
func Delete(name string) error {
	switch runtime.GOOS {
	case "darwin":
		return run(exec.Command("security", "delete-generic-password", "-s", service, "-a", name))
	case "linux":
		return run(exec.Command("secret-tool", "clear", "service", service, "account", name))
	case "windows":
		return credDelete(service + ":" + name)
	default:
		return nil
	}
}

func run(cmd *exec.Cmd) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// Known reports whether name is a secret willy uses: the email password, the Notion token, or an API key
// for a model provider (anything ending in -api-key, such as xai-api-key).
func Known(name string) bool {
	if name == EmailPassword || name == NotionToken {
		return true
	}
	base, ok := strings.CutSuffix(name, "-api-key")
	if !ok || base == "" {
		return false
	}
	for _, r := range base {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}
