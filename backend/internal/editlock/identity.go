package editlock

import (
	"os"
	"os/user"
	"strings"
)

const unknownIdentity = "unbekannt"

// CurrentIdentity returns the Windows login name (without domain) and the
// computer name, which together identify a lock holder to colleagues.
func CurrentIdentity() (userName, machine string) {
	userName = unknownIdentity
	if current, err := user.Current(); err == nil && current.Username != "" {
		userName = stripDomain(current.Username)
	}

	machine = unknownIdentity
	if host, err := os.Hostname(); err == nil && host != "" {
		machine = host
	}
	return userName, machine
}

// stripDomain turns "DOMAIN\name" into "name".
func stripDomain(account string) string {
	if i := strings.LastIndex(account, `\`); i >= 0 {
		return account[i+1:]
	}
	return account
}
