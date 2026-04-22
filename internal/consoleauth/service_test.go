package consoleauth

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"indie/internal/runtimeconfig"
)

func newTestService(t *testing.T) (*Service, *runtimeconfig.Store) {
	t.Helper()
	store, err := runtimeconfig.NewStore(filepath.Join(t.TempDir(), "runtime.db"))
	if err != nil {
		t.Fatalf("new runtime store: %v", err)
	}
	service := New(store, time.Hour)
	t.Cleanup(func() {
		_ = store.Close()
	})
	return service, store
}

func TestEnsureBootstrapAdminLoginAndPasswordChange(t *testing.T) {
	service, store := newTestService(t)
	ctx := context.Background()
	if err := service.EnsureBootstrapAdmin(ctx); err != nil {
		t.Fatalf("ensure bootstrap admin: %v", err)
	}
	users, err := store.ListConsoleUsers(runtimeconfig.ConsoleUserFilter{IncludeDisabled: true})
	if err != nil {
		t.Fatalf("list users: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("expected one bootstrap user, got %d", len(users))
	}
	if users[0].Username != DefaultBootstrapUsername || users[0].Role != runtimeconfig.ConsoleUserRoleAdmin {
		t.Fatalf("unexpected bootstrap user: %#v", users[0])
	}
	if !users[0].ForcePasswordChange {
		t.Fatalf("expected bootstrap admin to require password change")
	}

	viewer, sessionToken, err := service.Login(ctx, DefaultBootstrapUsername, DefaultBootstrapPassword, "127.0.0.1:1234", "unit-test")
	if err != nil {
		t.Fatalf("login bootstrap admin: %v", err)
	}
	if sessionToken == "" {
		t.Fatal("expected session token")
	}
	if !viewer.User.ForcePasswordChange {
		t.Fatalf("expected login viewer to carry password-change flag")
	}
	resolved, ok, err := service.ViewerForSession(ctx, sessionToken)
	if err != nil {
		t.Fatalf("viewer for session: %v", err)
	}
	if !ok || resolved.User.Username != DefaultBootstrapUsername {
		t.Fatalf("unexpected session resolution: ok=%v viewer=%#v", ok, resolved)
	}

	updated, err := service.ChangeOwnPassword(ctx, viewer, DefaultBootstrapPassword, "admin-reset-001")
	if err != nil {
		t.Fatalf("change own password: %v", err)
	}
	if updated.ForcePasswordChange {
		t.Fatalf("expected force password change flag to clear after password update")
	}
	if _, _, err := service.Login(ctx, DefaultBootstrapUsername, "admin-reset-001", "127.0.0.1:5678", "unit-test"); err != nil {
		t.Fatalf("login with updated password: %v", err)
	}
}

func TestCredentialVisibilityByRole(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	if err := service.EnsureBootstrapAdmin(ctx); err != nil {
		t.Fatalf("ensure bootstrap admin: %v", err)
	}
	adminViewer, _, err := service.Login(ctx, DefaultBootstrapUsername, DefaultBootstrapPassword, "127.0.0.1:1", "unit-test")
	if err != nil {
		t.Fatalf("login admin: %v", err)
	}
	member, err := service.CreateUser(ctx, adminViewer, "member-a", "member-pass-001", runtimeconfig.ConsoleUserRoleMember)
	if err != nil {
		t.Fatalf("create member: %v", err)
	}
	memberViewer, _, err := service.Login(ctx, member.Username, "member-pass-001", "127.0.0.1:2", "unit-test")
	if err != nil {
		t.Fatalf("login member: %v", err)
	}

	adminCredential, err := service.CreateCredential(ctx, adminViewer, adminViewer.User.ID, "admin-openai", runtimeconfig.CredentialKindAPIKey, "openai", "", "sk-admin-1234567890")
	if err != nil {
		t.Fatalf("create admin credential: %v", err)
	}
	memberCredential, err := service.CreateCredential(ctx, memberViewer, 0, "member-claude", runtimeconfig.CredentialKindBearerToken, "anthropic", "", "member-token-1234567890")
	if err != nil {
		t.Fatalf("create member credential: %v", err)
	}
	memberViewer, _, err = service.Login(ctx, member.Username, "member-pass-001", "127.0.0.1:3", "unit-test")
	if err != nil {
		t.Fatalf("refresh member login: %v", err)
	}

	adminList, err := service.ListCredentials(ctx, adminViewer)
	if err != nil {
		t.Fatalf("list admin credentials: %v", err)
	}
	memberList, err := service.ListCredentials(ctx, memberViewer)
	if err != nil {
		t.Fatalf("list member credentials: %v", err)
	}
	if len(adminList) != 2 {
		t.Fatalf("expected admin to see both credentials, got %d", len(adminList))
	}
	if len(memberList) != 1 || memberList[0].ID != memberCredential.ID {
		t.Fatalf("expected member to see only own credential, got %#v", memberList)
	}
	if memberViewer.CanSeeCredentialHash(adminCredential.SecretHash) {
		t.Fatalf("member should not see admin credential hash")
	}
	if !memberViewer.CanSeeCredentialHash(memberCredential.SecretHash) {
		t.Fatalf("member should see own credential hash")
	}
	matched, ok, err := service.FindCredentialByPresentedSecret(ctx, "member-token-1234567890")
	if err != nil {
		t.Fatalf("find credential by secret: %v", err)
	}
	if !ok || matched.ID != memberCredential.ID {
		t.Fatalf("unexpected credential match: ok=%v credential=%#v", ok, matched)
	}
}
