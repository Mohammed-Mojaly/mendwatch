package actions

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"log/slog"
	"strings"
	"sync"
)

// The first-admin form is open to anyone who can reach the hub until an admin
// exists. It also asks for this one-time code, which the hub writes only to its
// own log, so only someone with access to the server can finish setup.
var setupCode = sync.OnceValue(func() string {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no 0/O or 1/I
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b[0:4]) + "-" + string(b[4:8]) + "-" + string(b[8:12])
})

// SetupCode returns the hub's setup code and logs it, so the operator can read
// it with `docker compose logs hub` (or journalctl).
func SetupCode(_ context.Context) string {
	code := setupCode()
	slog.Warn("setup code for the first administrator: " + code)
	return code
}

// SetupCodeMatches compares a typed code, ignoring case, spaces and dashes.
func SetupCodeMatches(ctx context.Context, typed string) bool {
	norm := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r == '-' || r == ' ' {
				return -1
			}
			return r
		}, strings.ToUpper(strings.TrimSpace(s)))
	}
	want, got := norm(SetupCode(ctx)), norm(typed)
	return len(got) == len(want) && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
