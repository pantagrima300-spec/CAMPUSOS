package auth

import (
	"bufio"
	"context"
	"crypto/sha1" //nolint:gosec // the Pwned Passwords service is keyed by SHA-1; this is a lookup key, not a security hash
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// PwnedChecker asks the Pwned Passwords range API whether a password appears in known breaches.
//
// Privacy: only the first 5 hex characters of the password's SHA-1 are sent (k-anonymity); the password and the
// full hash never leave the server, and the rest of the match happens here. The request carries no cookies, no
// account data and a generic User-Agent. Padding is requested so the response size does not hint at the prefix's
// real match count. The caller is still telling a third party that "someone registered an account on this server
// at this moment", which is why the check is opt-in for the operator (PWNED_CHECK).
//
// Availability: any error or timeout means "unknown" and registration proceeds (fail open), because a third-party
// outage must not stop students registering. The service logs that it skipped the check, never the password.
type PwnedChecker struct {
	baseURL string
	client  *http.Client
}

const DefaultPwnedURL = "https://api.pwnedpasswords.com"

func NewPwnedChecker(baseURL string) *PwnedChecker {
	if baseURL == "" {
		baseURL = DefaultPwnedURL
	}
	return &PwnedChecker{
		baseURL: strings.TrimRight(baseURL, "/"),
		client: &http.Client{
			Timeout: 2 * time.Second,
			// A redirect could send the prefix somewhere else; the range endpoint never redirects.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Count returns how many times the password appears in the breach corpus (0 = not found).
func (c *PwnedChecker) Count(ctx context.Context, password string) (int, error) {
	sum := sha1.Sum([]byte(password)) //nolint:gosec
	full := strings.ToUpper(hex.EncodeToString(sum[:]))
	prefix, suffix := full[:5], full[5:]
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/range/"+prefix, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Add-Padding", "true")
	req.Header.Set("User-Agent", "campusos-password-check")
	res, err := c.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("pwned passwords: status %d", res.StatusCode)
	}
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		s, n, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(s, suffix) {
			continue
		}
		count, err := strconv.Atoi(strings.TrimSpace(n))
		if err != nil {
			return 0, fmt.Errorf("pwned passwords: bad count")
		}
		return count, nil // padded entries have count 0
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	return 0, nil
}
