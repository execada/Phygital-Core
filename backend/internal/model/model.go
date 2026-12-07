package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ID is a bigint identifier serialized as a JSON string (the frontend uses string ids).
type ID int64

func (i ID) Int64() int64                 { return int64(i) }
func (i ID) String() string               { return strconv.FormatInt(int64(i), 10) }
func (i ID) MarshalJSON() ([]byte, error) { return []byte(`"` + i.String() + `"`), nil }
func (i *ID) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		*i = 0
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid id: %w", err)
	}
	*i = ID(n)
	return nil
}
func (i *ID) Scan(v any) error {
	switch x := v.(type) {
	case nil:
		*i = 0
	case int64:
		*i = ID(x)
	case int32:
		*i = ID(x)
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		if err != nil {
			return err
		}
		*i = ID(n)
	case []byte:
		n, err := strconv.ParseInt(string(x), 10, 64)
		if err != nil {
			return err
		}
		*i = ID(n)
	default:
		return fmt.Errorf("cannot scan %T into ID", v)
	}
	return nil
}
func (i ID) Value() (driver.Value, error) { return int64(i), nil }

type Role string

const (
	RoleUser  Role = "USER"
	RoleAdmin Role = "ADMIN"
)

type UserStatus string

const (
	UserActive  UserStatus = "ACTIVE"
	UserBlocked UserStatus = "BLOCKED"
)

type User struct {
	ID            ID         `json:"id"`
	Email         string     `json:"email"`
	Role          Role       `json:"role"`
	Status        UserStatus `json:"status"`
	FirstName     string     `json:"firstName"`
	LastName      string     `json:"lastName"`
	Phone         string     `json:"phone"`
	Telegram      string     `json:"telegram"`
	BirthDate     *string    `json:"birthDate,omitempty"`
	Bio           string     `json:"bio"`
	AvatarURL     string     `json:"avatar"`
	EmailVerified bool       `json:"emailVerified"`
	MustChange    bool       `json:"mustChangePassword"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}

type UserPrivate struct {
	User
	PasswordHash string
	TokenVersion int
	DeletedAt    *time.Time
}

type TeamMember struct {
	UserID    ID        `json:"userId"`
	FirstName string    `json:"firstName"`
	LastName  string    `json:"lastName"`
	AvatarURL string    `json:"avatar"`
	Captain   bool      `json:"captain"`
	JoinedAt  time.Time `json:"joinedAt"`
}

// UserSearchItem is a minimal, non-sensitive card used to pick a teammate.
type UserSearchItem struct {
	ID          ID       `json:"id"`
	FirstName   string   `json:"firstName"`
	LastName    string   `json:"lastName"`
	AvatarURL   string   `json:"avatar"`
	Disciplines []string `json:"disciplines"`
}

type Team struct {
	ID          ID           `json:"id"`
	Name        string       `json:"name"`
	Discipline  string       `json:"discipline"`
	CaptainID   ID           `json:"captainId"`
	CaptainName string       `json:"captainName"`
	Members     []TeamMember `json:"members"`
	MemberCount int          `json:"memberCount"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt"`
}

type InvitationStatus string

const (
	InvitationPending   InvitationStatus = "pending"
	InvitationAccepted  InvitationStatus = "accepted"
	InvitationDeclined  InvitationStatus = "declined"
	InvitationCancelled InvitationStatus = "cancelled"
)

type Invitation struct {
	ID            ID               `json:"id"`
	TeamID        ID               `json:"teamId"`
	TeamName      string           `json:"teamName"`
	Discipline    string           `json:"discipline"`
	SenderID      ID               `json:"senderId"`
	SenderName    string           `json:"senderName"`
	RecipientID   ID               `json:"recipientId"`
	RecipientName string           `json:"recipientName"`
	Kind          string           `json:"kind"`
	Status        InvitationStatus `json:"status"`
	CreatedAt     time.Time        `json:"createdAt"`
	RespondedAt   *time.Time       `json:"respondedAt,omitempty"`
}

type Notification struct {
	ID            ID        `json:"id"`
	UserID        ID        `json:"userId"`
	Type          string    `json:"type"`
	Title         string    `json:"title"`
	Message       string    `json:"message"`
	Read          bool      `json:"read"`
	InvitationID  *ID       `json:"invitationId,omitempty"`
	ApplicationID *ID       `json:"applicationId,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
}

type Tournament struct {
	ID                 ID         `json:"id"`
	PublicNumber       string     `json:"publicNumber"`
	Name               string     `json:"name"`
	Discipline         string     `json:"discipline"`
	Format             string     `json:"format"`
	City               string     `json:"city"`
	Venue              string     `json:"venue"`
	ShortDescription   string     `json:"shortDescription"`
	Description        string     `json:"description"`
	StartAt            time.Time  `json:"startAt"`
	EndAt              time.Time  `json:"endAt"`
	RegistrationEndsAt *time.Time `json:"registrationEndsAt,omitempty"`
	ImageURL           string     `json:"imageUrl"`
	Rules              []string   `json:"rules"`
	TeamSize           int        `json:"teamSize"`
	MaxTeams           int        `json:"maxTeams"`
	OrganizerName      string     `json:"organizerName"`
	OrganizerURL       string     `json:"organizerUrl"`
	Prize              string     `json:"prize"`
	History            string     `json:"history"`
	WinnerTeamID       *ID        `json:"winnerTeamId,omitempty"`
	Stages             []Stage    `json:"stages"`
	Gallery            []string   `json:"gallery"`
	Status             string     `json:"status"`
	CreatedAt          time.Time  `json:"createdAt"`
	UpdatedAt          time.Time  `json:"updatedAt"`
}

type Stage struct {
	Position    int        `json:"position"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	StartAt     *time.Time `json:"startAt,omitempty"`
	EndAt       *time.Time `json:"endAt,omitempty"`
}

type ApplicationStatus string

const (
	ApplicationNew      ApplicationStatus = "NEW"
	ApplicationApproved ApplicationStatus = "APPROVED"
	ApplicationRejected ApplicationStatus = "REJECTED"
)

type Application struct {
	ID             ID                `json:"id"`
	TeamID         ID                `json:"teamId"`
	TeamName       string            `json:"teamName"`
	Discipline     string            `json:"discipline"`
	TournamentID   ID                `json:"tournamentId"`
	TournamentName string            `json:"tournamentName"`
	CaptainName    string            `json:"captainName"`
	AdditionalInfo string            `json:"additionalInfo"`
	Status         ApplicationStatus `json:"status"`
	CreatedAt      time.Time         `json:"createdAt"`
	UpdatedAt      time.Time         `json:"updatedAt"`
	DecidedAt      *time.Time        `json:"decidedAt,omitempty"`
}

type FeedbackStatus string

const (
	FeedbackNew        FeedbackStatus = "new"
	FeedbackInProgress FeedbackStatus = "in_progress"
	FeedbackClosed     FeedbackStatus = "closed"
)

type Feedback struct {
	ID        ID             `json:"id"`
	Name      string         `json:"name"`
	Email     string         `json:"email"`
	Topic     string         `json:"topic"`
	Message   string         `json:"message"`
	Status    FeedbackStatus `json:"status"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
	ViewedAt  *time.Time     `json:"viewedAt,omitempty"`
}

type AdminLog struct {
	ID         ID             `json:"id"`
	AdminID    *ID            `json:"adminId,omitempty"`
	AdminName  string         `json:"admin"`
	Action     string         `json:"action"`
	EntityType string         `json:"entityType"`
	EntityID   string         `json:"entityId"`
	Details    map[string]any `json:"details,omitempty"`
	IP         string         `json:"ip,omitempty"`
	CreatedAt  time.Time      `json:"date"`
}

type PageMeta struct {
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
}

type List[T any] struct {
	Items []T      `json:"items"`
	Meta  PageMeta `json:"meta"`
}

// Error is the transport-agnostic application error.
type Error struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func (e *Error) Error() string { return e.Message }

func Err(status int, code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

func Validation(fields map[string]string) *Error {
	return &Error{Status: 422, Code: "VALIDATION_ERROR", Message: "Проверьте правильность заполнения полей", Fields: fields}
}

func TournamentStatus(now time.Time, start, end time.Time) string {
	switch {
	case now.Before(start):
		return "UPCOMING"
	case now.After(end):
		return "FINISHED"
	default:
		return "ONGOING"
	}
}

func Marshal(v any) []byte { b, _ := json.Marshal(v); return b }
