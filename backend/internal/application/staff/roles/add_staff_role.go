package roles

import (
	"context"
	"database/sql"
	"errors"
	"log"

	"app/internal/permissions"
	"app/internal/schoollogs"
)

type AddStaffRoleInput struct {
	UserID  int64
	StaffID int64
	RoleID  int64
}

func (s *Service) AddStaffRole(ctx context.Context, i *AddStaffRoleInput) error {
	userID := i.UserID
	staffID := i.StaffID
	roleID := i.RoleID
	// Start tx
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		log.Println(err)
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Get staff and role data
	target, err := getStaffRoleTarget(ctx, tx, staffID, roleID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		} else {
			log.Println(err)
			return err
		}

	}

	if target.StaffSchoolID != target.RoleSchoolID {
		return ErrForbidden
	}

	// Check permissions
	if !permissions.Can(permissions.PermissionStaffRoleAdd, userID, target.StaffSchoolID, ctx, s.DB) {
		return ErrForbidden
	}

	// Check if the user can assign this role
	allowed, err := permissions.OwnsSchoolOrHasRoleAbovePosition(ctx, tx, userID, target.StaffSchoolID, target.RolePosition)
	if err != nil {
		log.Println(err)
		return err
	}

	if !allowed {
		return ErrForbidden
	}

	allowed, err = permissions.CanGrantRolePermissions(ctx, tx, userID, target.StaffSchoolID, roleID)
	if err != nil {
		log.Println(err)
		return err
	}
	if !allowed {
		return ErrForbidden
	}

	// Add role to staff member
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO staff_role_members (staff_id, role_id)
		VALUES ($1, $2)
		ON CONFLICT DO NOTHING
	`, staffID, roleID); err != nil {
		log.Println(err)
		return err
	}

	// Log action
	if err := schoollogs.StoreSchoolLog(target.StaffSchoolID, userID, schoollogs.ActionStaffRoleCreate, schoollogs.TypeCreate, "Staff role added", "{user} added the role '"+target.RoleName+"' to "+target.StaffName+".", tx, ctx, s.Sf, "{user} added role '"+target.RoleName+"' to staff member "+target.StaffName+"."); err != nil {
		log.Println(err)
		return err
	}

	// Commit
	if err := tx.Commit(); err != nil {
		log.Println(err)
		return err
	}

	return nil
}
