package guardians

import (
	"context"
	"log"
	"time"

	"app/internal/permissions"
	"app/internal/portalusers"
	"app/internal/uploads"
)

type ListGuardian struct {
	ID                int64
	Name              string
	LastName          string
	Email             string
	Phone             *string
	Notes             *string
	DateOfBirth       time.Time
	AccountEnabled    bool
	AccountActive     bool
	PfpObjectKey      *string
	PfpBucketName     *string
	ProfilePictureURL *string
}

type ListGuardiansResult struct {
	Access    permissions.AccessData
	Guardians []ListGuardian
}

type ListGuardiansInput struct {
	UserID   int64
	SchoolID int64
}

func (s *Service) ListGuardians(ctx context.Context, i *ListGuardiansInput) (*ListGuardiansResult, error) {
	if !permissions.Can(permissions.PermissionGuardianList, i.UserID, i.SchoolID, ctx, s.DB) {
		return nil, ErrForbidden
	}

	rows, err := s.DB.QueryContext(ctx, `
		SELECT
		    pu.id,
		    pu.name,
		    pu.last_name,
		    pu.email,
		    pu.phone,
		    pu.notes,
		    pu.date_of_birth,
		    pu.account_enabled,
		    pu.account_active,
			so.object_key,
			so.bucket_name
		FROM portal_users pu
		LEFT JOIN portal_user_profile_pictures pfp ON pu.id = pfp.portal_user_id
		LEFT JOIN storage_objects so ON so.id = pfp.storage_object_id AND so.status = $3
		WHERE pu.school_id = $1
		AND pu.account_type = $2
	`, i.SchoolID, portalusers.AccTypeGuardian, uploads.StatusDone)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var guardians []ListGuardian
	for rows.Next() {
		var g ListGuardian

		if err := rows.Scan(
			&g.ID,
			&g.Name,
			&g.LastName,
			&g.Email,
			&g.Phone,
			&g.Notes,
			&g.DateOfBirth,
			&g.AccountEnabled,
			&g.AccountActive,
			&g.PfpObjectKey,
			&g.PfpBucketName,
		); err != nil {
			log.Println(err)
			return nil, err
		}

		if g.PfpObjectKey != nil && g.PfpBucketName != nil {
			presignedURL, err := s.S3.PresignedGetObject(ctx, *g.PfpBucketName, *g.PfpObjectKey, 15*time.Minute, nil)
			if err != nil {
				log.Println(err)
				return nil, err
			}

			url := presignedURL.String()

			g.ProfilePictureURL = &url
		}

		guardians = append(guardians, g)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	access, err := permissions.GetAllUserPermissions(ctx, s.DB, i.UserID, i.SchoolID)
	if err != nil {
		log.Println(err)
		return nil, err
	}

	return &ListGuardiansResult{
		Access:    access,
		Guardians: guardians,
	}, nil
}
