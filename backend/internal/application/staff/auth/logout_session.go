package auth

import (
	"context"
	"database/sql"
	"errors"
	"log"

	"github.com/alexedwards/argon2id"
)

type LogoutSessionInput struct {
	UserID    int64
	SessionID int64
	TokenHash []byte
	Password  string
}

type LogoutSessionResult struct {
	Current bool
}

func (s *Service) LogoutSession(ctx context.Context, i *LogoutSessionInput) (*LogoutSessionResult, error) {
	if i.SessionID <= 0 || i.Password == "" {
		return nil, ErrUnprocessableEntity
	}

	var passwordHash string
	if err := s.DB.QueryRowContext(ctx, `
		SELECT password_hash FROM users WHERE id = $1
	`, i.UserID).Scan(&passwordHash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUnauthorized
		}
		log.Println(err)
		return nil, err
	}

	match, err := argon2id.ComparePasswordAndHash(i.Password, passwordHash)
	if err != nil {
		log.Println(err)
		return nil, err
	}
	if !match {
		return nil, ErrUnauthorized
	}

	var res LogoutSessionResult
	if err := s.DB.QueryRowContext(ctx, `
		UPDATE sessions
		SET revoked_at = NOW(), revoke_note = 'Session signed out by account owner'
		WHERE id = $1
		AND user_id = $2
		AND expires_at > NOW()
		AND revoked_at IS NULL
		RETURNING token_hash = $3
	`, i.SessionID, i.UserID, i.TokenHash).Scan(&res.Current); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		log.Println(err)
		return nil, err
	}

	return &res, nil
}
