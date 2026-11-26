package posts

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"app/internal/mailer"
	"app/internal/permissions"
	"app/internal/schoollogs"

	"github.com/wneessen/go-mail"
)

type CreatePostInput struct {
	InvalidPayload bool
	UserID         int64
	CourseID       int64
	Notify         bool
	Data           Post
}

type CreatePostResult struct {
	ID           int64
	AffectedRows int64
}

func (svc *Service) CreatePost(ctx context.Context, i *CreatePostInput) (*CreatePostResult, error) {
	userID := i.UserID
	courseID := i.CourseID
	p := i.Data

	var schoolID int64
	var courseName string
	if err := svc.DB.QueryRowContext(ctx, `
		SELECT y.school_id, c.name
		FROM courses c
		JOIN grades g
		ON c.grade_id = g.id
		JOIN academic_years y
		ON G.academic_year_id = y.id
		WHERE c.id = $1
	`, courseID).Scan(&schoolID, &courseName); err != nil {
		log.Println(err)
		return nil, err
	}

	if !permissions.Can(permissions.PermissionCoursePostCreate, userID, schoolID, ctx, svc.DB) {
		return nil, ErrForbidden
	}

	if i.InvalidPayload {
		return nil, ErrBadRequest
	}

	validated, err := parseAndValidate(p)
	p = validated
	if err != nil {
		log.Println(err)
		return nil, ErrUnprocessableEntity
	}

	id, err := svc.Sf.NextID()
	if err != nil {
		log.Println(err)
		return nil, err
	}

	tx, err := svc.DB.BeginTx(ctx, nil)
	if err != nil {
		log.Println(err)
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `
		INSERT INTO course_posts (id, course_id, author_id, title, body, accent_color, show_until)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, id, courseID, userID, p.Title, p.Body, p.AccentColor, p.ShowUntil)
	if err != nil {
		log.Println(err)
		return nil, err
	}

	affectedRows, err := res.RowsAffected()
	if err != nil {
		log.Println(err)
		return nil, err
	}

	if i.Notify {
		rows, err := tx.QueryContext(ctx, `
			SELECT DISTINCT pu.email
			FROM assigned_course_students acs
			JOIN portal_users pu ON pu.id = acs.portal_user_id
			WHERE acs.course_id = $1
			AND pu.account_type = 'student'
			AND TRIM(pu.email) <> ''
		`, courseID)
		if err != nil {
			log.Println(err)
			return nil, err
		}
		defer func() { _ = rows.Close() }()

		frontendURL := strings.TrimRight(strings.TrimSpace(os.Getenv("FRONTEND_URL")), "/")
		postURL := fmt.Sprintf("%s/app/portal/student/posts/%d", frontendURL, id)
		body, err := mailer.RenderTemplate("course_post", mailer.TemplateData{CourseName: courseName, PostTitle: p.Title, URL: postURL})
		if err != nil {
			return nil, err
		}
		purpose := mailer.MailQueuePurpose("course_post_created")
		var mailQueue []mailer.MailQueue
		for rows.Next() {
			var email string
			if err := rows.Scan(&email); err != nil {
				log.Println(err)
				return nil, err
			}

			mailQueue = append(mailQueue, mailer.MailQueue{
				To:          email,
				Subject:     fmt.Sprintf("New post in %s: %s", courseName, p.Title),
				ContentType: mail.TypeTextHTML,
				Importance:  mail.ImportanceNormal,
				Body:        body,
				Purpose:     &purpose,
			})
		}
		if err := rows.Err(); err != nil {
			log.Println(err)
			return nil, err
		}
		if err := rows.Close(); err != nil {
			log.Println(err)
			return nil, err
		}
		if len(mailQueue) > 0 && frontendURL == "" {
			err := fmt.Errorf("FRONTEND_URL env var not set")
			log.Println(err)
			return nil, err
		}

		// Keep each insert below PostgreSQL's parameter limit (nine per email).
		const batchSize = 1000
		for start := 0; start < len(mailQueue); start += batchSize {
			end := min(start+batchSize, len(mailQueue))
			if err := mailer.AppendMailQueue(mailQueue[start:end], svc.Sf, tx, ctx); err != nil {
				log.Println(err)
				return nil, err
			}
		}
	}

	if err := schoollogs.StoreSchoolLog(schoolID, userID, schoollogs.ActionPostCreate, schoollogs.TypeCreate, "Post created", "{user} created the post '"+p.Title+"'.", tx, ctx, svc.Sf, "{user} created post '"+p.Title+"' with accent color '#"+p.AccentColor+"'."); err != nil {
		log.Println(err)
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		log.Println(err)
		return nil, err
	}

	return &CreatePostResult{ID: id, AffectedRows: affectedRows}, nil
}
