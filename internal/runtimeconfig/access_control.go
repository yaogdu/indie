package runtimeconfig

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"
)

const (
	ConsoleUserRoleAdmin  = "admin"
	ConsoleUserRoleMember = "member"

	CredentialKindAPIKey      = "api_key"
	CredentialKindBearerToken = "bearer_token"
	CredentialKindSession     = "session_token"
	CredentialKindIndieToken  = "indie_token"
)

var ErrConsoleUserNotFound = errors.New("console user not found")
var ErrConsoleSessionNotFound = errors.New("console session not found")
var ErrConsoleCredentialNotFound = errors.New("console credential not found")

type ConsoleUser struct {
	ID                  int64     `json:"id"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	Username            string    `json:"username"`
	Role                string    `json:"role"`
	ForcePasswordChange bool      `json:"force_password_change"`
	Disabled            bool      `json:"disabled"`
}

type ConsoleUserFilter struct {
	IncludeDisabled bool
	Limit           int
}

type ConsoleUserSession struct {
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	UserID     int64     `json:"user_id"`
	TokenHash  string    `json:"-"`
	RemoteAddr string    `json:"remote_addr,omitempty"`
	UserAgent  string    `json:"user_agent,omitempty"`
	Revoked    bool      `json:"revoked"`
}

type ConsoleCredential struct {
	ID            int64     `json:"id"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
	LastSeenAt    time.Time `json:"last_seen_at,omitempty"`
	OwnerUserID   int64     `json:"owner_user_id"`
	Label         string    `json:"label"`
	Kind          string    `json:"kind"`
	Provider      string    `json:"provider,omitempty"`
	ProfileID     string    `json:"profile_id,omitempty"`
	SecretHash    string    `json:"-"`
	SecretPreview string    `json:"secret_preview,omitempty"`
	Enabled       bool      `json:"enabled"`
}

type ConsoleCredentialFilter struct {
	OwnerUserID     int64
	IncludeDisabled bool
	Limit           int
}

func NormalizeConsoleUserRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case ConsoleUserRoleAdmin:
		return ConsoleUserRoleAdmin
	default:
		return ConsoleUserRoleMember
	}
}

func NormalizeCredentialKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case CredentialKindAPIKey:
		return CredentialKindAPIKey
	case CredentialKindSession:
		return CredentialKindSession
	case CredentialKindIndieToken:
		return CredentialKindIndieToken
	case CredentialKindBearerToken:
		fallthrough
	default:
		return CredentialKindBearerToken
	}
}

func HashConsoleSecret(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func ConsoleSecretPreview(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if len(raw) <= 8 {
		return raw
	}
	return raw[:4] + "..." + raw[len(raw)-4:]
}

func (s *Store) CountConsoleUsers() (int, error) {
	if s == nil || s.db == nil {
		return 0, errors.New("store is not initialized")
	}
	var count int
	if err := s.queryRow(`SELECT COUNT(1) FROM console_users`).Scan(&count); err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) CreateConsoleUser(user ConsoleUser, passwordHash string) (ConsoleUser, error) {
	if s == nil || s.db == nil {
		return ConsoleUser{}, errors.New("store is not initialized")
	}
	username := strings.TrimSpace(user.Username)
	if username == "" {
		return ConsoleUser{}, errors.New("username is required")
	}
	passwordHash = strings.TrimSpace(passwordHash)
	if passwordHash == "" {
		return ConsoleUser{}, errors.New("password hash is required")
	}
	now := time.Now().UTC().Unix()
	created := ConsoleUser{
		CreatedAt:           time.Unix(now, 0).UTC(),
		UpdatedAt:           time.Unix(now, 0).UTC(),
		Username:            username,
		Role:                NormalizeConsoleUserRole(user.Role),
		ForcePasswordChange: user.ForcePasswordChange,
		Disabled:            user.Disabled,
	}
	if s.postgres {
		if err := s.queryRow(`INSERT INTO console_users (created_unix, updated_unix, username, password_hash, role, force_password_change, disabled) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			now, now, created.Username, passwordHash, created.Role, boolInt(created.ForcePasswordChange), boolInt(created.Disabled),
		).Scan(&created.ID); err != nil {
			return ConsoleUser{}, err
		}
		return created, nil
	}
	res, err := s.exec(`INSERT INTO console_users (created_unix, updated_unix, username, password_hash, role, force_password_change, disabled) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		now, now, created.Username, passwordHash, created.Role, boolInt(created.ForcePasswordChange), boolInt(created.Disabled),
	)
	if err != nil {
		return ConsoleUser{}, err
	}
	created.ID, _ = res.LastInsertId()
	return created, nil
}

func scanConsoleUser(scanner interface{ Scan(dest ...any) error }) (ConsoleUser, string, error) {
	var createdUnix, updatedUnix int64
	var forceChange, disabled int
	var user ConsoleUser
	var passwordHash string
	if err := scanner.Scan(&user.ID, &createdUnix, &updatedUnix, &user.Username, &passwordHash, &user.Role, &forceChange, &disabled); err != nil {
		return ConsoleUser{}, "", err
	}
	user.CreatedAt = time.Unix(createdUnix, 0).UTC()
	user.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	user.Role = NormalizeConsoleUserRole(user.Role)
	user.ForcePasswordChange = forceChange > 0
	user.Disabled = disabled > 0
	return user, passwordHash, nil
}

func (s *Store) GetConsoleUserByUsername(username string) (ConsoleUser, string, bool, error) {
	if s == nil || s.db == nil {
		return ConsoleUser{}, "", false, errors.New("store is not initialized")
	}
	row := s.queryRow(`SELECT id, created_unix, updated_unix, username, password_hash, role, force_password_change, disabled FROM console_users WHERE username = ?`, strings.TrimSpace(username))
	user, passwordHash, err := scanConsoleUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ConsoleUser{}, "", false, nil
		}
		return ConsoleUser{}, "", false, err
	}
	return user, passwordHash, true, nil
}

func (s *Store) GetConsoleUserByID(id int64) (ConsoleUser, string, bool, error) {
	if s == nil || s.db == nil {
		return ConsoleUser{}, "", false, errors.New("store is not initialized")
	}
	row := s.queryRow(`SELECT id, created_unix, updated_unix, username, password_hash, role, force_password_change, disabled FROM console_users WHERE id = ?`, id)
	user, passwordHash, err := scanConsoleUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ConsoleUser{}, "", false, nil
		}
		return ConsoleUser{}, "", false, err
	}
	return user, passwordHash, true, nil
}

func (s *Store) ListConsoleUsers(filter ConsoleUserFilter) ([]ConsoleUser, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is not initialized")
	}
	query := `SELECT id, created_unix, updated_unix, username, password_hash, role, force_password_change, disabled FROM console_users`
	args := make([]any, 0, 2)
	if !filter.IncludeDisabled {
		query += ` WHERE disabled = 0`
	}
	query += ` ORDER BY username ASC`
	if filter.Limit > 0 {
		query += ` LIMIT ?`
		args = append(args, filter.Limit)
	}
	rows, err := s.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ConsoleUser, 0, 8)
	for rows.Next() {
		user, _, err := scanConsoleUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) UpdateConsoleUser(user ConsoleUser) (ConsoleUser, error) {
	if s == nil || s.db == nil {
		return ConsoleUser{}, errors.New("store is not initialized")
	}
	if user.ID == 0 {
		return ConsoleUser{}, errors.New("user id is required")
	}
	now := time.Now().UTC().Unix()
	user.Role = NormalizeConsoleUserRole(user.Role)
	if _, err := s.exec(`UPDATE console_users SET updated_unix = ?, role = ?, force_password_change = ?, disabled = ? WHERE id = ?`,
		now, user.Role, boolInt(user.ForcePasswordChange), boolInt(user.Disabled), user.ID,
	); err != nil {
		return ConsoleUser{}, err
	}
	updated, _, ok, err := s.GetConsoleUserByID(user.ID)
	if err != nil {
		return ConsoleUser{}, err
	}
	if !ok {
		return ConsoleUser{}, ErrConsoleUserNotFound
	}
	return updated, nil
}

func (s *Store) SetConsoleUserPassword(userID int64, passwordHash string, forcePasswordChange bool) (ConsoleUser, error) {
	if s == nil || s.db == nil {
		return ConsoleUser{}, errors.New("store is not initialized")
	}
	passwordHash = strings.TrimSpace(passwordHash)
	if userID == 0 || passwordHash == "" {
		return ConsoleUser{}, errors.New("user id and password hash are required")
	}
	now := time.Now().UTC().Unix()
	if _, err := s.exec(`UPDATE console_users SET updated_unix = ?, password_hash = ?, force_password_change = ? WHERE id = ?`, now, passwordHash, boolInt(forcePasswordChange), userID); err != nil {
		return ConsoleUser{}, err
	}
	updated, _, ok, err := s.GetConsoleUserByID(userID)
	if err != nil {
		return ConsoleUser{}, err
	}
	if !ok {
		return ConsoleUser{}, ErrConsoleUserNotFound
	}
	return updated, nil
}

func (s *Store) DeleteConsoleUser(userID int64) error {
	if s == nil || s.db == nil {
		return errors.New("store is not initialized")
	}
	if userID == 0 {
		return errors.New("user id is required")
	}
	if _, err := s.exec(`DELETE FROM console_user_sessions WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if _, err := s.exec(`DELETE FROM console_credentials WHERE owner_user_id = ?`, userID); err != nil {
		return err
	}
	res, err := s.exec(`DELETE FROM console_users WHERE id = ?`, userID)
	if err != nil {
		return err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return ErrConsoleUserNotFound
	}
	return nil
}

func scanConsoleSession(scanner interface{ Scan(dest ...any) error }) (ConsoleUserSession, error) {
	var createdUnix, updatedUnix, expiresUnix int64
	var revoked int
	var session ConsoleUserSession
	if err := scanner.Scan(&session.ID, &createdUnix, &updatedUnix, &expiresUnix, &session.UserID, &session.TokenHash, &session.RemoteAddr, &session.UserAgent, &revoked); err != nil {
		return ConsoleUserSession{}, err
	}
	session.CreatedAt = time.Unix(createdUnix, 0).UTC()
	session.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	session.ExpiresAt = time.Unix(expiresUnix, 0).UTC()
	session.Revoked = revoked > 0
	return session, nil
}

func (s *Store) CreateConsoleUserSession(session ConsoleUserSession) (ConsoleUserSession, error) {
	if s == nil || s.db == nil {
		return ConsoleUserSession{}, errors.New("store is not initialized")
	}
	if session.UserID == 0 || strings.TrimSpace(session.TokenHash) == "" || session.ExpiresAt.IsZero() {
		return ConsoleUserSession{}, errors.New("user id, token hash and expiry are required")
	}
	now := time.Now().UTC().Unix()
	created := ConsoleUserSession{
		CreatedAt:  time.Unix(now, 0).UTC(),
		UpdatedAt:  time.Unix(now, 0).UTC(),
		ExpiresAt:  session.ExpiresAt.UTC(),
		UserID:     session.UserID,
		TokenHash:  strings.TrimSpace(session.TokenHash),
		RemoteAddr: strings.TrimSpace(session.RemoteAddr),
		UserAgent:  strings.TrimSpace(session.UserAgent),
		Revoked:    session.Revoked,
	}
	if s.postgres {
		if err := s.queryRow(`INSERT INTO console_user_sessions (created_unix, updated_unix, expires_unix, user_id, token_hash, remote_addr, user_agent, revoked) VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			now, now, created.ExpiresAt.Unix(), created.UserID, created.TokenHash, created.RemoteAddr, created.UserAgent, boolInt(created.Revoked),
		).Scan(&created.ID); err != nil {
			return ConsoleUserSession{}, err
		}
		return created, nil
	}
	res, err := s.exec(`INSERT INTO console_user_sessions (created_unix, updated_unix, expires_unix, user_id, token_hash, remote_addr, user_agent, revoked) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		now, now, created.ExpiresAt.Unix(), created.UserID, created.TokenHash, created.RemoteAddr, created.UserAgent, boolInt(created.Revoked),
	)
	if err != nil {
		return ConsoleUserSession{}, err
	}
	created.ID, _ = res.LastInsertId()
	return created, nil
}

func (s *Store) GetConsoleUserSession(tokenHash string) (ConsoleUserSession, ConsoleUser, bool, error) {
	if s == nil || s.db == nil {
		return ConsoleUserSession{}, ConsoleUser{}, false, errors.New("store is not initialized")
	}
	row := s.queryRow(`SELECT id, created_unix, updated_unix, expires_unix, user_id, token_hash, remote_addr, user_agent, revoked FROM console_user_sessions WHERE token_hash = ?`, strings.TrimSpace(tokenHash))
	session, err := scanConsoleSession(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ConsoleUserSession{}, ConsoleUser{}, false, nil
		}
		return ConsoleUserSession{}, ConsoleUser{}, false, err
	}
	user, _, ok, err := s.GetConsoleUserByID(session.UserID)
	if err != nil || !ok {
		return ConsoleUserSession{}, ConsoleUser{}, false, err
	}
	return session, user, true, nil
}

func (s *Store) RevokeConsoleUserSession(tokenHash string) error {
	if s == nil || s.db == nil {
		return errors.New("store is not initialized")
	}
	now := time.Now().UTC().Unix()
	res, err := s.exec(`UPDATE console_user_sessions SET updated_unix = ?, revoked = 1 WHERE token_hash = ?`, now, strings.TrimSpace(tokenHash))
	if err != nil {
		return err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return ErrConsoleSessionNotFound
	}
	return nil
}

func (s *Store) DeleteExpiredConsoleUserSessions(now time.Time) error {
	if s == nil || s.db == nil {
		return errors.New("store is not initialized")
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	_, err := s.exec(`DELETE FROM console_user_sessions WHERE expires_unix <= ? OR revoked = 1`, now.UTC().Unix())
	return err
}

func scanConsoleCredential(scanner interface{ Scan(dest ...any) error }) (ConsoleCredential, error) {
	var createdUnix, updatedUnix, lastSeenUnix int64
	var enabled int
	var item ConsoleCredential
	if err := scanner.Scan(&item.ID, &createdUnix, &updatedUnix, &lastSeenUnix, &item.OwnerUserID, &item.Label, &item.Kind, &item.Provider, &item.ProfileID, &item.SecretHash, &item.SecretPreview, &enabled); err != nil {
		return ConsoleCredential{}, err
	}
	item.CreatedAt = time.Unix(createdUnix, 0).UTC()
	item.UpdatedAt = time.Unix(updatedUnix, 0).UTC()
	if lastSeenUnix > 0 {
		item.LastSeenAt = time.Unix(lastSeenUnix, 0).UTC()
	}
	item.Kind = NormalizeCredentialKind(item.Kind)
	item.Provider = strings.ToLower(strings.TrimSpace(item.Provider))
	item.ProfileID = strings.TrimSpace(item.ProfileID)
	item.SecretHash = strings.TrimSpace(item.SecretHash)
	item.SecretPreview = strings.TrimSpace(item.SecretPreview)
	item.Enabled = enabled > 0
	return item, nil
}

func (s *Store) CreateConsoleCredential(item ConsoleCredential) (ConsoleCredential, error) {
	if s == nil || s.db == nil {
		return ConsoleCredential{}, errors.New("store is not initialized")
	}
	if item.OwnerUserID == 0 {
		return ConsoleCredential{}, errors.New("owner_user_id is required")
	}
	item.Label = strings.TrimSpace(item.Label)
	item.Kind = NormalizeCredentialKind(item.Kind)
	item.Provider = strings.ToLower(strings.TrimSpace(item.Provider))
	item.ProfileID = strings.TrimSpace(item.ProfileID)
	item.SecretHash = strings.TrimSpace(item.SecretHash)
	item.SecretPreview = strings.TrimSpace(item.SecretPreview)
	if item.Label == "" || item.SecretHash == "" {
		return ConsoleCredential{}, errors.New("label and secret_hash are required")
	}
	now := time.Now().UTC().Unix()
	if !item.Enabled {
		item.Enabled = true
	}
	created := ConsoleCredential{
		CreatedAt:     time.Unix(now, 0).UTC(),
		UpdatedAt:     time.Unix(now, 0).UTC(),
		OwnerUserID:   item.OwnerUserID,
		Label:         item.Label,
		Kind:          item.Kind,
		Provider:      item.Provider,
		ProfileID:     item.ProfileID,
		SecretHash:    item.SecretHash,
		SecretPreview: item.SecretPreview,
		Enabled:       item.Enabled,
	}
	if s.postgres {
		if err := s.queryRow(`INSERT INTO console_credentials (created_unix, updated_unix, last_seen_unix, owner_user_id, label, kind, provider, profile_id, secret_hash, secret_preview, enabled) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			now, now, 0, created.OwnerUserID, created.Label, created.Kind, created.Provider, created.ProfileID, created.SecretHash, created.SecretPreview, boolInt(created.Enabled),
		).Scan(&created.ID); err != nil {
			return ConsoleCredential{}, err
		}
		return created, nil
	}
	res, err := s.exec(`INSERT INTO console_credentials (created_unix, updated_unix, last_seen_unix, owner_user_id, label, kind, provider, profile_id, secret_hash, secret_preview, enabled) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		now, now, 0, created.OwnerUserID, created.Label, created.Kind, created.Provider, created.ProfileID, created.SecretHash, created.SecretPreview, boolInt(created.Enabled),
	)
	if err != nil {
		return ConsoleCredential{}, err
	}
	created.ID, _ = res.LastInsertId()
	return created, nil
}

func (s *Store) ListConsoleCredentials(filter ConsoleCredentialFilter) ([]ConsoleCredential, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store is not initialized")
	}
	query := `SELECT id, created_unix, updated_unix, last_seen_unix, owner_user_id, label, kind, provider, profile_id, secret_hash, secret_preview, enabled FROM console_credentials`
	args := make([]any, 0, 2)
	clauses := make([]string, 0, 2)
	if filter.OwnerUserID > 0 {
		clauses = append(clauses, `owner_user_id = ?`)
		args = append(args, filter.OwnerUserID)
	}
	if !filter.IncludeDisabled {
		clauses = append(clauses, `enabled = 1`)
	}
	if len(clauses) > 0 {
		query += ` WHERE ` + strings.Join(clauses, ` AND `)
	}
	query += ` ORDER BY label ASC, id ASC`
	if filter.Limit > 0 {
		query += ` LIMIT ?`
		args = append(args, filter.Limit)
	}
	rows, err := s.query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ConsoleCredential, 0, 8)
	for rows.Next() {
		item, err := scanConsoleCredential(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Label == out[j].Label {
			return out[i].ID < out[j].ID
		}
		return out[i].Label < out[j].Label
	})
	return out, nil
}

func (s *Store) GetConsoleCredentialByID(id int64) (ConsoleCredential, bool, error) {
	if s == nil || s.db == nil {
		return ConsoleCredential{}, false, errors.New("store is not initialized")
	}
	row := s.queryRow(`SELECT id, created_unix, updated_unix, last_seen_unix, owner_user_id, label, kind, provider, profile_id, secret_hash, secret_preview, enabled FROM console_credentials WHERE id = ?`, id)
	item, err := scanConsoleCredential(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ConsoleCredential{}, false, nil
		}
		return ConsoleCredential{}, false, err
	}
	return item, true, nil
}

func (s *Store) FindConsoleCredentialBySecretHash(secretHash string) (ConsoleCredential, bool, error) {
	if s == nil || s.db == nil {
		return ConsoleCredential{}, false, errors.New("store is not initialized")
	}
	row := s.queryRow(`SELECT id, created_unix, updated_unix, last_seen_unix, owner_user_id, label, kind, provider, profile_id, secret_hash, secret_preview, enabled FROM console_credentials WHERE secret_hash = ?`, strings.TrimSpace(secretHash))
	item, err := scanConsoleCredential(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ConsoleCredential{}, false, nil
		}
		return ConsoleCredential{}, false, err
	}
	return item, true, nil
}

func (s *Store) UpdateConsoleCredential(item ConsoleCredential) (ConsoleCredential, error) {
	if s == nil || s.db == nil {
		return ConsoleCredential{}, errors.New("store is not initialized")
	}
	if item.ID == 0 {
		return ConsoleCredential{}, errors.New("credential id is required")
	}
	now := time.Now().UTC().Unix()
	item.Kind = NormalizeCredentialKind(item.Kind)
	item.Provider = strings.ToLower(strings.TrimSpace(item.Provider))
	item.ProfileID = strings.TrimSpace(item.ProfileID)
	item.Label = strings.TrimSpace(item.Label)
	if item.Label == "" {
		return ConsoleCredential{}, errors.New("label is required")
	}
	if _, err := s.exec(`UPDATE console_credentials SET updated_unix = ?, owner_user_id = ?, label = ?, kind = ?, provider = ?, profile_id = ?, enabled = ? WHERE id = ?`,
		now, item.OwnerUserID, item.Label, item.Kind, item.Provider, item.ProfileID, boolInt(item.Enabled), item.ID,
	); err != nil {
		return ConsoleCredential{}, err
	}
	updated, ok, err := s.GetConsoleCredentialByID(item.ID)
	if err != nil {
		return ConsoleCredential{}, err
	}
	if !ok {
		return ConsoleCredential{}, ErrConsoleCredentialNotFound
	}
	return updated, nil
}

func (s *Store) DeleteConsoleCredential(id int64) error {
	if s == nil || s.db == nil {
		return errors.New("store is not initialized")
	}
	res, err := s.exec(`DELETE FROM console_credentials WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return ErrConsoleCredentialNotFound
	}
	return nil
}

func (s *Store) TouchConsoleCredential(secretHash string, seenAt time.Time) error {
	if s == nil || s.db == nil {
		return errors.New("store is not initialized")
	}
	if seenAt.IsZero() {
		seenAt = time.Now().UTC()
	}
	now := seenAt.UTC().Unix()
	_, err := s.exec(`UPDATE console_credentials SET updated_unix = ?, last_seen_unix = ? WHERE secret_hash = ?`, now, now, strings.TrimSpace(secretHash))
	return err
}
