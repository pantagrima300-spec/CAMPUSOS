package auth

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

type fakeStore struct {
	mu     sync.Mutex
	users  map[string]UserWithHash
	tokens map[string]*fakeToken
	audits []string
	n      int
}

type fakeToken struct {
	userID, family string
	expires        time.Time
	revoked        bool
}

func newFakeStore() *fakeStore {
	return &fakeStore{users: map[string]UserWithHash{}, tokens: map[string]*fakeToken{}}
}

func key(h []byte) string { return fmt.Sprintf("%x", h) }

func (f *fakeStore) CreateUser(_ context.Context, email, hash, name string) (User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if strings.EqualFold(u.Email, email) {
			return User{}, ErrEmailTaken
		}
	}
	f.n++
	u := User{ID: fmt.Sprintf("user-%d", f.n), Email: email, DisplayName: name}
	f.users[u.ID] = UserWithHash{User: u, PasswordHash: hash}
	return u, nil
}

func (f *fakeStore) UserByEmail(_ context.Context, email string) (UserWithHash, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Email == email {
			return u, nil
		}
	}
	return UserWithHash{}, ErrNotFound
}

func (f *fakeStore) UserByID(_ context.Context, id string) (User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.users[id]; ok {
		return u.User, nil
	}
	return User{}, ErrNotFound
}

func (f *fakeStore) CreateRefreshToken(_ context.Context, t RefreshToken) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	f.tokens[key(t.Hash)] = &fakeToken{userID: t.UserID, family: fmt.Sprintf("fam-%d", f.n), expires: t.ExpiresAt}
	return nil
}

func (f *fakeStore) RotateRefreshToken(_ context.Context, old []byte, next RefreshToken) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tokens[key(old)]
	if !ok {
		return "", ErrTokenInvalid
	}
	if t.revoked {
		for _, o := range f.tokens {
			if o.family == t.family {
				o.revoked = true
			}
		}
		return t.userID, ErrTokenReused
	}
	if time.Now().After(t.expires) {
		return t.userID, ErrTokenInvalid
	}
	t.revoked = true
	f.tokens[key(next.Hash)] = &fakeToken{userID: t.userID, family: t.family, expires: next.ExpiresAt}
	return t.userID, nil
}

func (f *fakeStore) RevokeRefreshToken(_ context.Context, hash []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.tokens[key(hash)]; ok {
		for _, o := range f.tokens {
			if o.family == t.family {
				o.revoked = true
			}
		}
	}
	return nil
}

func (f *fakeStore) PasswordHashByID(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.users[id]; ok {
		return u.PasswordHash, nil
	}
	return "", ErrNotFound
}

func (f *fakeStore) SetPassword(_ context.Context, id, hash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok {
		return ErrNotFound
	}
	u.PasswordHash = hash
	f.users[id] = u
	return nil
}

func (f *fakeStore) RevokeAllRefreshTokens(_ context.Context, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range f.tokens {
		if t.userID == userID {
			t.revoked = true
		}
	}
	return nil
}

func (f *fakeStore) Audit(_ context.Context, userID, action string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.audits = append(f.audits, userID+":"+action)
}

func (f *fakeStore) RecentLoginFailures(_ context.Context, userID string, _ time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, a := range f.audits {
		if a == userID+":login_failed" {
			n++
		}
	}
	return n, nil
}

func (f *fakeStore) hasAudit(s string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.audits {
		if strings.HasSuffix(a, ":"+s) {
			return true
		}
	}
	return false
}
