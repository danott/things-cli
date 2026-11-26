package things

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	keychainService = "things-cli"
	keychainAccount = "auth-token"
	envVarName      = "THINGS_AUTH_TOKEN"
)

// Where an auth token came from.
const (
	TokenFromFlag     = "the --auth-token flag"
	TokenFromEnv      = "the " + envVarName + " environment variable"
	TokenFromKeychain = "the macOS Keychain"
	TokenFromThings   = "the Things database"
)

// ResolveAuthToken returns the auth token using the priority order:
// 1. Explicit token (from --auth-token flag)
// 2. THINGS_AUTH_TOKEN environment variable
// 3. macOS Keychain
// 4. The Things database, where Things keeps the token it checks
func ResolveAuthToken(explicit string) (string, error) {
	token, _, err := ResolveAuthTokenSource(explicit)
	return token, err
}

// ResolveAuthTokenSource is ResolveAuthToken, also saying where the token
// came from.
func ResolveAuthTokenSource(explicit string) (token, source string, err error) {
	if explicit != "" {
		return explicit, TokenFromFlag, nil
	}
	if token := os.Getenv(envVarName); token != "" {
		return token, TokenFromEnv, nil
	}
	if token, err := KeychainGet(); err == nil && token != "" {
		return token, TokenFromKeychain, nil
	}
	if token := databaseToken(); token != "" {
		return token, TokenFromThings, nil
	}
	return "", "", fmt.Errorf("no auth token found. Turn on Things > Settings > General > Enable Things URLs, or run: things auth set")
}

// databaseToken reads the token from the Things database, or "".
func databaseToken() string {
	db, err := OpenDB()
	if err != nil {
		return ""
	}
	defer db.Close()
	token, _ := db.AuthToken()
	return token
}

// URLSchemeEnabled reports Things' "Enable Things URLs" setting; ok is false
// when it can't be read.
func URLSchemeEnabled() (enabled, ok bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, false
	}
	plist := home + "/Library/Group Containers/JLMPQHK86H.com.culturedcode.ThingsMac/Library/Preferences/JLMPQHK86H.com.culturedcode.ThingsMac.plist"
	out, err := exec.Command("plutil", "-extract", "uriSchemeEnabled", "raw", plist).Output()
	if err != nil {
		return false, false
	}
	return strings.TrimSpace(string(out)) == "true", true
}

// KeychainGet retrieves the auth token from macOS Keychain.
func KeychainGet() (string, error) {
	cmd := exec.Command("security", "find-generic-password",
		"-s", keychainService,
		"-a", keychainAccount,
		"-w",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("keychain: %s", strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

// KeychainSet stores the auth token in macOS Keychain.
func KeychainSet(token string) error {
	// Delete first to avoid "already exists" error
	_ = KeychainDelete()
	cmd := exec.Command("security", "add-generic-password",
		"-s", keychainService,
		"-a", keychainAccount,
		"-w", token,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("keychain set: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

// KeychainDelete removes the auth token from macOS Keychain.
func KeychainDelete() error {
	cmd := exec.Command("security", "delete-generic-password",
		"-s", keychainService,
		"-a", keychainAccount,
	)
	return cmd.Run()
}

// AuthStatus describes where the auth token comes from, without printing
// it, and warns about a stale Keychain copy or Things URLs being off.
func AuthStatus() string {
	var lines []string
	_, source, err := ResolveAuthTokenSource("")
	if err != nil {
		lines = append(lines, "Auth token: not found",
			"",
			"Turn on Things > Settings > General > Enable Things URLs; things-cli reads the token from the Things database.",
			"Or store one with `things auth set`, or set "+envVarName+".")
	} else {
		lines = append(lines, "Auth token: read from "+source)
	}
	kc, kcErr := KeychainGet()
	if dbToken := databaseToken(); kcErr == nil && kc != "" && dbToken != "" && kc != dbToken {
		lines = append(lines, "",
			"Warning: the token in the macOS Keychain differs from the one Things has, so it's probably stale.",
			"Run `things auth delete` to use the one from the Things database.")
	}
	if enabled, ok := URLSchemeEnabled(); ok && !enabled {
		lines = append(lines, "", "Warning: Things URLs are turned off (Things > Settings > General > Enable Things URLs), so writes won't apply.")
	}
	return strings.Join(lines, "\n")
}
