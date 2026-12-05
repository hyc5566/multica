package handler

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/auth"
	"github.com/multica-ai/multica/server/internal/testutil"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestVerificationCodeTenMinuteLifetime(t *testing.T) {
	// Use the fixture's existing user so this test creates no account/workspace.
	email := handlerTestEmail
	dbfx.Cleanup(t, `DELETE FROM verification_code WHERE email = $1`, email)
	req := testutil.JSONRequest(http.MethodPost, "/auth/send-code", map[string]string{"email": email})
	testutil.Call(t, testHandler.SendCode, req).Want(http.StatusOK)
	code, err := testHandler.Queries.GetLatestVerificationCode(context.Background(), db.GetLatestVerificationCodeParams{
		Email:   email,
		Purpose: auth.VerificationPurposeLogin,
	})
	if err != nil {
		t.Fatal(err)
	}
	remaining := time.Until(code.ExpiresAt.Time)
	if remaining < 9*time.Minute+55*time.Second || remaining > 10*time.Minute {
		t.Fatalf("issued lifetime=%v, want 10 minutes", remaining)
	}
}
