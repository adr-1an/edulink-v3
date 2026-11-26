package auth

import (
	"context"
	"database/sql"
	"log"
	"time"
)

type ListSessionsInput struct {
	UserID    int64
	TokenHash []byte
}

type ListSessionsResult struct {
	Sessions []Session
}

type Session struct {
	ID        int64
	IP        *string
	UserAgent *string
	CreatedAt time.Time
	ExpiresAt time.Time
	Current   bool
}

func (s *Service) ListSessions(ctx context.Context, i *ListSessionsInput) (*ListSessionsResult, error) {
	res := ListSessionsResult{Sessions: make([]Session, 0)}
	type pendingSession struct {
		Index     int
		TokenHash []byte
	}
	var pending []pendingSession

	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, host(created_from_ip), user_agent, created_at, expires_at, token_hash = $2, token_hash
		FROM sessions
		WHERE user_id = $1
		AND expires_at > NOW()
		AND revoked_at IS NULL
		ORDER BY created_at DESC
	`, i.UserID, i.TokenHash)
	if err != nil {
		log.Println(err)
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var session Session
		var id sql.NullInt64
		var tokenHash []byte
		if err := rows.Scan(
			&id,
			&session.IP,
			&session.UserAgent,
			&session.CreatedAt,
			&session.ExpiresAt,
			&session.Current,
			&tokenHash,
		); err != nil {
			log.Println(err)
			return nil, err
		}
		session.ID = id.Int64
		if !id.Valid {
			pending = append(pending, pendingSession{Index: len(res.Sessions), TokenHash: tokenHash})
		}
		res.Sessions = append(res.Sessions, session)
	}

	if err := rows.Err(); err != nil {
		log.Println(err)
		return nil, err
	}
	if err := rows.Close(); err != nil {
		log.Println(err)
		return nil, err
	}

	// Assign Snowflake IDs to sessions created before the ID column existed.
	// Close the result set first so this also works with a single DB connection.
	for _, session := range pending {
		id, err := s.Sf.NextID()
		if err != nil {
			log.Println(err)
			return nil, err
		}
		if err := s.DB.QueryRowContext(ctx, `
			UPDATE sessions
			SET id = COALESCE(id, $1)
			WHERE token_hash = $2 AND user_id = $3
			RETURNING id
		`, id, session.TokenHash, i.UserID).Scan(&res.Sessions[session.Index].ID); err != nil {
			log.Println(err)
			return nil, err
		}
	}

	return &res, nil
}
