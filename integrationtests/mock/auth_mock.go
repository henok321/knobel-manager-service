package mock

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"firebase.google.com/go/v4/auth"

	"github.com/henok321/knobel-manager-service/api/middleware"
)

type FirebaseAuthMock struct{}

// GetUsers, like the real client, refuses more than 100 identifiers in one call.
const maxIdentifiersPerLookup = 100

// VerifyIDToken treats the token string as the UID; the health-check probe token must fail.
func (m FirebaseAuthMock) VerifyIDToken(_ context.Context, idToken string) (*auth.Token, error) {
	if idToken == "health-check-invalid-token" {
		return nil, fmt.Errorf("invalid token")
	}

	return &auth.Token{
		UID:    idToken,
		Claims: map[string]any{"email": idToken + "@example.org"},
	}, nil
}

// GetUserByEmail fails for anything but "<uid>@example.org", as the real client does.
// "unverified" and "broken" exercise the two error shapes the real client can produce.
func (m FirebaseAuthMock) GetUserByEmail(_ context.Context, email string) (*auth.UserRecord, error) {
	switch email {
	case "broken@example.org":
		return nil, fmt.Errorf("firebase is unavailable")
	case "unverified@example.org":
		record := userRecord("unverified")
		record.EmailVerified = false

		return record, nil
	}

	uid, ok := strings.CutSuffix(email, "@example.org")
	if !ok {
		// The real client validates the address format before it looks anything up.
		if _, err := mail.ParseAddress(email); err != nil {
			return nil, fmt.Errorf("invalid email: %w", err)
		}

		return nil, middleware.ErrUserNotFound
	}

	if uid == "" || uid == "ghost" {
		return nil, middleware.ErrUserNotFound
	}

	return userRecord(uid), nil
}

func (m FirebaseAuthMock) GetUsers(_ context.Context, identifiers []auth.UserIdentifier) (*auth.GetUsersResult, error) {
	if len(identifiers) > maxIdentifiersPerLookup {
		return nil, fmt.Errorf("too many identifiers: %d", len(identifiers))
	}

	result := &auth.GetUsersResult{}

	for _, id := range identifiers {
		if uid, ok := id.(auth.UIDIdentifier); ok {
			result.Users = append(result.Users, userRecord(uid.UID))
		}
	}

	return result, nil
}

func userRecord(uid string) *auth.UserRecord {
	return &auth.UserRecord{UserInfo: &auth.UserInfo{UID: uid, Email: uid + "@example.org"}, EmailVerified: true}
}
