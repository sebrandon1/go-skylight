package cmd

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
)

// sessionCacheFile sits next to the config file. It holds the last access
// token so the next run can reuse it instead of rotating the refresh token.
const sessionCacheFile = "session.json"

// sessionExpiryMargin treats a cached access token as expired this long
// before the server says it is, so a run doesn't start with a token that
// lapses mid-request.
const sessionExpiryMargin = 60 * time.Second

// sessionCache is the on-disk access token cache. RefreshTokenSHA256 ties it to
// the refresh token it was issued with: after a new login, or an edit of the
// config, the hash no longer matches and the cache is ignored.
type sessionCache struct {
	AccessToken        string    `json:"access_token"`
	ExpiresAt          time.Time `json:"expires_at"`
	RefreshTokenSHA256 string    `json:"refresh_token_sha256"`
}

// sessionClock is the clock for cache expiry; tests replace it.
var sessionClock = time.Now

func sessionCachePath() (string, error) {
	path, err := resolveConfigPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), sessionCacheFile), nil
}

func hashRefreshToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// sessionCacheEnabled reports whether a run may read and write the cache. It
// is only for a refresh token that lives in the config file. A token passed
// with --refresh-token, or one only in SKYLIGHT_REFRESH_TOKEN, is the caller's
// to manage, so the CLI keeps nothing derived from it on disk.
func sessionCacheEnabled(token string, preferFile bool) bool {
	if !preferFile {
		return false
	}
	if saved, err := readConfigValues(); err == nil && saved[cfgRefreshToken] != "" {
		return true
	}
	return os.Getenv(cfgRefreshToken) != token
}

// cachedAccessToken returns the cached access token for refreshToken, or ""
// when there is none, it belongs to another refresh token, or it expires
// within sessionExpiryMargin.
func cachedAccessToken(refreshToken string) string {
	path, err := sessionCachePath()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var c sessionCache
	if json.Unmarshal(raw, &c) != nil || c.AccessToken == "" ||
		c.RefreshTokenSHA256 != hashRefreshToken(refreshToken) ||
		!sessionClock().Add(sessionExpiryMargin).Before(c.ExpiresAt) {
		return ""
	}
	return c.AccessToken
}

// saveSessionCache records tok, issued in exchange for a refresh token whose
// replacement is refreshToken. Call it while holding the config lock. A token
// without an expiry is not cached, and any older cache is removed.
func saveSessionCache(tok *lib.OAuthTokenResponse, refreshToken string) {
	path, err := sessionCachePath()
	if err != nil {
		return
	}
	if tok.ExpiresIn <= 0 || tok.AccessToken == "" {
		removeSessionCache()
		return
	}
	//nolint:gosec // G117: caching the access token is the point; the file is 0600 next to the config.
	data, err := json.Marshal(sessionCache{
		AccessToken:        tok.AccessToken,
		ExpiresAt:          sessionClock().Add(time.Duration(tok.ExpiresIn) * time.Second).UTC(),
		RefreshTokenSHA256: hashRefreshToken(refreshToken),
	})
	if err != nil {
		return
	}
	if err := writeFileAtomic(path, data); err != nil {
		fmt.Fprintf(os.Stderr, "warning: could not cache the access token, the next run will log in again: %v\n", err)
	}
}

// removeSessionCache deletes the cache, for example after the server rejected
// the refresh token it belongs to.
func removeSessionCache() {
	path, err := sessionCachePath()
	if err != nil {
		return
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "warning: could not remove %s: %v\n", path, err)
	}
}
