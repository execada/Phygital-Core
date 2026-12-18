package api

import (
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/phygitalcore/backend/internal/model"
	"github.com/phygitalcore/backend/internal/security"
)

var phoneRe = regexp.MustCompile(`^[+0-9()\-\s]{0,30}$`)
var telegramRe = regexp.MustCompile(`^@?[A-Za-z0-9_]{0,64}$`)

func validEmail(v string) bool {
	if len(v) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(v)
	if err != nil || !strings.EqualFold(addr.Address, v) || !strings.Contains(v, "@") {
		return false
	}
	domain := v[strings.LastIndex(v, "@")+1:]
	dot := strings.LastIndex(domain, ".")
	return dot > 0 && len(domain)-dot-1 >= 2
}

func clean(v string) string { return strings.TrimSpace(v) }

func validateName(fields map[string]string, key, v string) string {
	v = clean(v)
	if n := utf8.RuneCountInString(v); n < 1 || n > 100 {
		fields[key] = "от 1 до 100 символов"
	}
	return v
}

func validateProfile(fields map[string]string, in *model.ProfileInput) {
	in.FirstName = validateName(fields, "firstName", in.FirstName)
	in.LastName = validateName(fields, "lastName", in.LastName)
	in.Phone = clean(in.Phone)
	in.Telegram = clean(in.Telegram)
	in.Bio = clean(in.Bio)
	in.Avatar = clean(in.Avatar)
	if !phoneRe.MatchString(in.Phone) {
		fields["phone"] = "некорректный телефон"
	}
	if !telegramRe.MatchString(in.Telegram) {
		fields["telegram"] = "некорректный Telegram"
	}
	if utf8.RuneCountInString(in.Bio) > 2000 {
		fields["bio"] = "не более 2000 символов"
	}
	if in.BirthDate != "" {
		t, err := time.Parse("2006-01-02", in.BirthDate)
		if err != nil || t.After(time.Now()) || t.Year() < 1900 {
			fields["birthDate"] = "некорректная дата"
		}
	}
	if len(in.Avatar) > 512 {
		fields["avatar"] = "слишком длинная ссылка"
	}
}

func validateProfilePatch(fields map[string]string, in *model.ProfilePatch) {
	// Validate only the provided fields, using the same normalization as the full form.
	values := model.ProfileInput{FirstName: "-", LastName: "-"}
	pairs := []struct{ incoming, normalized *string }{
		{in.FirstName, &values.FirstName}, {in.LastName, &values.LastName},
		{in.Phone, &values.Phone}, {in.Telegram, &values.Telegram},
		{in.BirthDate, &values.BirthDate}, {in.Bio, &values.Bio}, {in.Avatar, &values.Avatar},
	}
	for _, pair := range pairs {
		if pair.incoming != nil {
			*pair.normalized = *pair.incoming
		}
	}
	validateProfile(fields, &values)
	for _, pair := range pairs {
		if pair.incoming != nil {
			*pair.incoming = *pair.normalized
		}
	}
}

func validatePassword(fields map[string]string, key, v string) {
	if utf8.RuneCountInString(v) < 8 {
		fields[key] = "минимум 8 символов"
	}
	if len(v) > 72 {
		fields[key] = "не более 72 байт в UTF-8"
	}
}

func parseIDParam(r *http.Request, name string) (model.ID, error) {
	v := r.PathValue(name)
	id, err := parseID(v)
	if err != nil {
		return 0, model.Err(400, "INVALID_ID", "Некорректный идентификатор")
	}
	return id, nil
}

func parseID(v string) (model.ID, error) { return security.ParseID(v) }
