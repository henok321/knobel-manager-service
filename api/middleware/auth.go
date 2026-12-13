package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"firebase.google.com/go/v4/auth"
)

type userContextKey string

const userKey userContextKey = "user"

type FirebaseAuth interface {
	VerifyIDToken(ctx context.Context, idToken string) (*auth.Token, error)
	GetUserByEmail(ctx context.Context, email string) (*auth.UserRecord, error)
	GetUsers(ctx context.Context, identifiers []auth.UserIdentifier) (*auth.GetUsersResult, error)
}

// ErrUserNotFound lets a stand-in for the Firebase client report a missing user: the SDK's own
// user-not-found error is internal and cannot be built outside firebase.google.com/go/v4.
var ErrUserNotFound = errors.New("user not found")

func IsUserNotFound(err error) bool {
	return auth.IsUserNotFound(err) || errors.Is(err, ErrUserNotFound)
}

type User struct {
	Sub   string
	Email string
}

func UserFromContext(ctx context.Context) (*User, bool) {
	user, ok := ctx.Value(userKey).(*User)
	return user, ok
}

func ContextWithUser(ctx context.Context, user *User) context.Context {
	return context.WithValue(ctx, userKey, user)
}

func Authentication(authClient FirebaseAuth) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			authorizationHeader := request.Header.Get("Authorization")

			if authorizationHeader == "" {
				http.Error(writer, `{"error": "unauthorized"}`, http.StatusUnauthorized)
				return
			}

			tokenParts := strings.Split(authorizationHeader, " ")

			requestContext := request.Context()

			if len(tokenParts) != 2 || tokenParts[0] != "Bearer" {
				slog.InfoContext(requestContext, "Malformed token")
				http.Error(writer, `{"error": "unauthorized"}`, http.StatusUnauthorized)

				return
			}

			idToken := tokenParts[1]

			token, err := authClient.VerifyIDToken(requestContext, idToken)
			if err != nil {
				slog.InfoContext(requestContext, "Cannot verify token", "error", err)
				http.Error(writer, `{"error": "unauthorized"}`, http.StatusUnauthorized)

				return
			}

			email, _ := token.Claims["email"].(string)

			userContext := &User{
				Sub:   token.UID,
				Email: email,
			}

			ctx := ContextWithUser(requestContext, userContext)

			slog.InfoContext(ctx, "Request authenticated")

			next.ServeHTTP(writer, request.WithContext(ctx))
		})
	}
}
