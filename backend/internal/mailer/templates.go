package mailer

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"os"
	"strings"
)

//go:embed templates/*.html
var templateFiles embed.FS

// TemplateData contains plain values; html/template escapes them for email HTML.
type TemplateData struct {
	AppName    string
	Name       string
	URL        string
	OldEmail   string
	NewEmail   string
	CourseName string
	PostTitle  string
}

// Each message gets its own template set so its content definitions stay isolated.
var emailTemplates = func() map[string]*template.Template {
	names := []string{
		"registration", "password_reset", "email_verification", "email_changed",
		"password_changed", "staff_invitation", "account_activation", "course_post",
	}
	templates := make(map[string]*template.Template, len(names))
	for _, name := range names {
		templates[name] = template.Must(template.ParseFS(templateFiles,
			"templates/layout.html", "templates/"+name+".html"))
	}
	return templates
}()

// RenderTemplate renders a complete HTML email.
func RenderTemplate(name string, data TemplateData) (string, error) {
	t, ok := emailTemplates[name]
	if !ok {
		return "", fmt.Errorf("unknown email template %q", name)
	}
	if data.AppName == "" {
		data.AppName = strings.TrimSpace(os.Getenv("APP_NAME"))
	}
	if data.AppName == "" {
		data.AppName = "EduLink"
	}

	var body bytes.Buffer
	if err := t.ExecuteTemplate(&body, "layout", data); err != nil {
		return "", fmt.Errorf("render email template %q: %w", name, err)
	}
	return body.String(), nil
}
