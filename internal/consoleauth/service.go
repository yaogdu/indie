package consoleauth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"indie/internal/runtimeconfig"
)

const (
	DefaultBootstrapUsername = "admin"
	DefaultBootstrapPassword = "admin"
)

var ErrInvalidCredentials = errors.New("invalid credentials")
var ErrPasswordChangeRequired = errors.New("password change required")
var ErrForbidden = errors.New("forbidden")

type Viewer struct {
	User            runtimeconfig.ConsoleUser         `json:"user"`
	CredentialIDs   []int64                           `json:"credential_ids,omitempty"`
	CredentialKinds []string                          `json:"credential_kinds,omitempty"`
	CredentialMap   map[string]struct{}               `json:"-"`
	Credentials     []runtimeconfig.ConsoleCredential `json:"credentials,omitempty"`
}

type Service struct {
	store      *runtimeconfig.Store
	sessionTTL time.Duration
	now        func() time.Time
}

func New(store *runtimeconfig.Store, sessionTTL time.Duration) *Service {
	if sessionTTL <= 0 {
		sessionTTL = 12 * time.Hour
	}
	return &Service{
		store:      store,
		sessionTTL: sessionTTL,
		now:        time.Now,
	}
}

func (s *Service) EnsureBootstrapAdmin(ctx context.Context) error {
	_ = ctx
	if s == nil || s.store == nil {
		return errors.New("console auth service is not initialized")
	}
	count, err := s.store.CountConsoleUsers()
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	hash, err := HashPassword(DefaultBootstrapPassword)
	if err != nil {
		return err
	}
	_, err = s.store.CreateConsoleUser(runtimeconfig.ConsoleUser{
		Username:            DefaultBootstrapUsername,
		Role:                runtimeconfig.ConsoleUserRoleAdmin,
		ForcePasswordChange: true,
	}, hash)
	if err == nil {
		return nil
	}
	if _, _, ok, lookupErr := s.store.GetConsoleUserByUsername(DefaultBootstrapUsername); lookupErr == nil && ok {
		return nil
	}
	return err
}

func HashPassword(password string) (string, error) {
	password = strings.TrimSpace(password)
	if password == "" {
		return "", errors.New("password is required")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("generate password hash: %w", err)
	}
	return string(hash), nil
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(strings.TrimSpace(hash)), []byte(strings.TrimSpace(password))) == nil
}

func (s *Service) Login(ctx context.Context, username, password, remoteAddr, userAgent string) (Viewer, string, error) {
	_ = ctx
	if s == nil || s.store == nil {
		return Viewer{}, "", errors.New("console auth service is not initialized")
	}
	user, passwordHash, ok, err := s.store.GetConsoleUserByUsername(strings.TrimSpace(username))
	if err != nil {
		return Viewer{}, "", err
	}
	if !ok || user.Disabled || !CheckPassword(passwordHash, password) {
		return Viewer{}, "", ErrInvalidCredentials
	}
	token, err := randomToken(32)
	if err != nil {
		return Viewer{}, "", err
	}
	expiresAt := s.now().UTC().Add(s.sessionTTL)
	_, err = s.store.CreateConsoleUserSession(runtimeconfig.ConsoleUserSession{
		UserID:     user.ID,
		TokenHash:  runtimeconfig.HashConsoleSecret(token),
		RemoteAddr: strings.TrimSpace(remoteAddr),
		UserAgent:  strings.TrimSpace(userAgent),
		ExpiresAt:  expiresAt,
	})
	if err != nil {
		return Viewer{}, "", err
	}
	viewer, err := s.buildViewer(user)
	if err != nil {
		return Viewer{}, "", err
	}
	return viewer, token, nil
}

func (s *Service) Logout(ctx context.Context, sessionToken string) error {
	_ = ctx
	if s == nil || s.store == nil {
		return errors.New("console auth service is not initialized")
	}
	hash := runtimeconfig.HashConsoleSecret(sessionToken)
	if hash == "" {
		return nil
	}
	if err := s.store.RevokeConsoleUserSession(hash); err != nil && !errors.Is(err, runtimeconfig.ErrConsoleSessionNotFound) {
		return err
	}
	return nil
}

func (s *Service) ViewerForSession(ctx context.Context, sessionToken string) (Viewer, bool, error) {
	_ = ctx
	if s == nil || s.store == nil {
		return Viewer{}, false, errors.New("console auth service is not initialized")
	}
	hash := runtimeconfig.HashConsoleSecret(sessionToken)
	if hash == "" {
		return Viewer{}, false, nil
	}
	session, user, ok, err := s.store.GetConsoleUserSession(hash)
	if err != nil || !ok {
		return Viewer{}, ok, err
	}
	now := s.now().UTC()
	if session.Revoked || !session.ExpiresAt.After(now) || user.Disabled {
		return Viewer{}, false, nil
	}
	viewer, err := s.buildViewer(user)
	if err != nil {
		return Viewer{}, false, err
	}
	return viewer, true, nil
}

func (s *Service) ChangeOwnPassword(ctx context.Context, viewer Viewer, currentPassword, nextPassword string) (runtimeconfig.ConsoleUser, error) {
	_ = ctx
	if s == nil || s.store == nil {
		return runtimeconfig.ConsoleUser{}, errors.New("console auth service is not initialized")
	}
	user, passwordHash, ok, err := s.store.GetConsoleUserByID(viewer.User.ID)
	if err != nil {
		return runtimeconfig.ConsoleUser{}, err
	}
	if !ok {
		return runtimeconfig.ConsoleUser{}, runtimeconfig.ErrConsoleUserNotFound
	}
	if !CheckPassword(passwordHash, currentPassword) {
		return runtimeconfig.ConsoleUser{}, ErrInvalidCredentials
	}
	hash, err := HashPassword(nextPassword)
	if err != nil {
		return runtimeconfig.ConsoleUser{}, err
	}
	return s.store.SetConsoleUserPassword(user.ID, hash, false)
}

func (s *Service) ResetUserPassword(ctx context.Context, viewer Viewer, userID int64, nextPassword string, forcePasswordChange bool) (runtimeconfig.ConsoleUser, error) {
	_ = ctx
	if !viewer.IsAdmin() {
		return runtimeconfig.ConsoleUser{}, ErrForbidden
	}
	hash, err := HashPassword(nextPassword)
	if err != nil {
		return runtimeconfig.ConsoleUser{}, err
	}
	return s.store.SetConsoleUserPassword(userID, hash, forcePasswordChange)
}

func (v Viewer) IsAdmin() bool {
	return strings.EqualFold(strings.TrimSpace(v.User.Role), runtimeconfig.ConsoleUserRoleAdmin)
}

func (v Viewer) CanSeeCredentialHash(hash string) bool {
	if v.IsAdmin() {
		return true
	}
	_, ok := v.CredentialMap[strings.TrimSpace(hash)]
	return ok
}

func (s *Service) ListUsers(ctx context.Context, viewer Viewer) ([]runtimeconfig.ConsoleUser, error) {
	_ = ctx
	if !viewer.IsAdmin() {
		return nil, ErrForbidden
	}
	return s.store.ListConsoleUsers(runtimeconfig.ConsoleUserFilter{IncludeDisabled: true})
}

func (s *Service) CreateUser(ctx context.Context, viewer Viewer, username, password, role string) (runtimeconfig.ConsoleUser, error) {
	_ = ctx
	if !viewer.IsAdmin() {
		return runtimeconfig.ConsoleUser{}, ErrForbidden
	}
	hash, err := HashPassword(password)
	if err != nil {
		return runtimeconfig.ConsoleUser{}, err
	}
	return s.store.CreateConsoleUser(runtimeconfig.ConsoleUser{
		Username:            strings.TrimSpace(username),
		Role:                runtimeconfig.NormalizeConsoleUserRole(role),
		ForcePasswordChange: true,
	}, hash)
}

func (s *Service) DeleteUser(ctx context.Context, viewer Viewer, userID int64) error {
	_ = ctx
	if !viewer.IsAdmin() {
		return ErrForbidden
	}
	if viewer.User.ID == userID {
		return errors.New("cannot delete current user")
	}
	return s.store.DeleteConsoleUser(userID)
}

func (s *Service) UpdateUserRole(ctx context.Context, viewer Viewer, userID int64, role string, disabled bool) (runtimeconfig.ConsoleUser, error) {
	_ = ctx
	if !viewer.IsAdmin() {
		return runtimeconfig.ConsoleUser{}, ErrForbidden
	}
	user, _, ok, err := s.store.GetConsoleUserByID(userID)
	if err != nil {
		return runtimeconfig.ConsoleUser{}, err
	}
	if !ok {
		return runtimeconfig.ConsoleUser{}, runtimeconfig.ErrConsoleUserNotFound
	}
	if viewer.User.ID == userID && disabled {
		return runtimeconfig.ConsoleUser{}, errors.New("cannot disable current user")
	}
	user.Role = runtimeconfig.NormalizeConsoleUserRole(role)
	user.Disabled = disabled
	return s.store.UpdateConsoleUser(user)
}

func (s *Service) ListCredentials(ctx context.Context, viewer Viewer) ([]runtimeconfig.ConsoleCredential, error) {
	_ = ctx
	if viewer.IsAdmin() {
		return s.store.ListConsoleCredentials(runtimeconfig.ConsoleCredentialFilter{IncludeDisabled: true})
	}
	return s.store.ListConsoleCredentials(runtimeconfig.ConsoleCredentialFilter{OwnerUserID: viewer.User.ID, IncludeDisabled: true})
}

func (s *Service) CreateCredential(ctx context.Context, viewer Viewer, ownerUserID int64, label, kind, provider, profileID, secret string) (runtimeconfig.ConsoleCredential, error) {
	_ = ctx
	if !viewer.IsAdmin() {
		ownerUserID = viewer.User.ID
	}
	if ownerUserID == 0 {
		ownerUserID = viewer.User.ID
	}
	return s.store.CreateConsoleCredential(runtimeconfig.ConsoleCredential{
		OwnerUserID:   ownerUserID,
		Label:         strings.TrimSpace(label),
		Kind:          runtimeconfig.NormalizeCredentialKind(kind),
		Provider:      strings.ToLower(strings.TrimSpace(provider)),
		ProfileID:     strings.TrimSpace(profileID),
		SecretHash:    runtimeconfig.HashConsoleSecret(secret),
		SecretPreview: runtimeconfig.ConsoleSecretPreview(secret),
		Enabled:       true,
	})
}

func (s *Service) DeleteCredential(ctx context.Context, viewer Viewer, credentialID int64) error {
	_ = ctx
	item, ok, err := s.store.GetConsoleCredentialByID(credentialID)
	if err != nil {
		return err
	}
	if !ok {
		return runtimeconfig.ErrConsoleCredentialNotFound
	}
	if !viewer.IsAdmin() && item.OwnerUserID != viewer.User.ID {
		return ErrForbidden
	}
	return s.store.DeleteConsoleCredential(credentialID)
}

func (s *Service) UpdateCredential(ctx context.Context, viewer Viewer, item runtimeconfig.ConsoleCredential) (runtimeconfig.ConsoleCredential, error) {
	_ = ctx
	current, ok, err := s.store.GetConsoleCredentialByID(item.ID)
	if err != nil {
		return runtimeconfig.ConsoleCredential{}, err
	}
	if !ok {
		return runtimeconfig.ConsoleCredential{}, runtimeconfig.ErrConsoleCredentialNotFound
	}
	if !viewer.IsAdmin() && current.OwnerUserID != viewer.User.ID {
		return runtimeconfig.ConsoleCredential{}, ErrForbidden
	}
	if !viewer.IsAdmin() {
		item.OwnerUserID = viewer.User.ID
	}
	if item.OwnerUserID == 0 {
		item.OwnerUserID = current.OwnerUserID
	}
	if strings.TrimSpace(item.Label) == "" {
		item.Label = current.Label
	}
	if strings.TrimSpace(item.Kind) == "" {
		item.Kind = current.Kind
	}
	if strings.TrimSpace(item.Provider) == "" {
		item.Provider = current.Provider
	}
	if strings.TrimSpace(item.ProfileID) == "" {
		item.ProfileID = current.ProfileID
	}
	return s.store.UpdateConsoleCredential(item)
}

func (s *Service) FindCredentialByPresentedSecret(ctx context.Context, secret string) (runtimeconfig.ConsoleCredential, bool, error) {
	_ = ctx
	if s == nil || s.store == nil {
		return runtimeconfig.ConsoleCredential{}, false, errors.New("console auth service is not initialized")
	}
	hash := runtimeconfig.HashConsoleSecret(secret)
	if hash == "" {
		return runtimeconfig.ConsoleCredential{}, false, nil
	}
	item, ok, err := s.store.FindConsoleCredentialBySecretHash(hash)
	if err != nil || !ok {
		return item, ok, err
	}
	if !item.Enabled {
		return runtimeconfig.ConsoleCredential{}, false, nil
	}
	_ = s.store.TouchConsoleCredential(hash, s.now().UTC())
	return item, true, nil
}

func (s *Service) buildViewer(user runtimeconfig.ConsoleUser) (Viewer, error) {
	viewer := Viewer{User: user, CredentialMap: map[string]struct{}{}}
	if user.ID == 0 {
		return viewer, nil
	}
	filter := runtimeconfig.ConsoleCredentialFilter{OwnerUserID: user.ID, IncludeDisabled: false}
	if user.Role == runtimeconfig.ConsoleUserRoleAdmin {
		filter = runtimeconfig.ConsoleCredentialFilter{IncludeDisabled: false}
	}
	credentials, err := s.store.ListConsoleCredentials(filter)
	if err != nil {
		return Viewer{}, err
	}
	viewer.Credentials = credentials
	viewer.CredentialIDs = make([]int64, 0, len(credentials))
	viewer.CredentialKinds = make([]string, 0, len(credentials))
	for _, item := range credentials {
		viewer.CredentialIDs = append(viewer.CredentialIDs, item.ID)
		viewer.CredentialKinds = append(viewer.CredentialKinds, item.Kind)
		if !viewer.IsAdmin() {
			viewer.CredentialMap[item.SecretHash] = struct{}{}
		}
	}
	return viewer, nil
}

func randomToken(numBytes int) (string, error) {
	if numBytes <= 0 {
		numBytes = 32
	}
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate session token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
