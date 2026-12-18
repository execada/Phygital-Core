package model

type RegisterInput struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Password  string `json:"password"`
}

type ProfileInput struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Phone     string `json:"phone"`
	Telegram  string `json:"telegram"`
	BirthDate string `json:"birthDate"`
	Bio       string `json:"bio"`
	Avatar    string `json:"avatar"`
}

type ProfilePatch struct {
	FirstName *string `json:"firstName"`
	LastName  *string `json:"lastName"`
	Phone     *string `json:"phone"`
	Telegram  *string `json:"telegram"`
	BirthDate *string `json:"birthDate"`
	Bio       *string `json:"bio"`
	Avatar    *string `json:"avatar"`
}

type AdminUserInput struct {
	FirstName string     `json:"firstName"`
	LastName  string     `json:"lastName"`
	Email     string     `json:"email"`
	Phone     string     `json:"phone"`
	Telegram  string     `json:"telegram"`
	BirthDate string     `json:"birthDate"`
	Bio       string     `json:"bio"`
	Avatar    string     `json:"avatar"`
	Role      Role       `json:"role"`
	Status    UserStatus `json:"status"`
	Password  string     `json:"password"`
}

type EmailChangeRequest struct {
	NewEmail        string `json:"newEmail"`
	CurrentPassword string `json:"currentPassword"`
}

type EmailChangeConfirm struct {
	NewEmail string `json:"newEmail"`
	Code     string `json:"code"`
}

type TournamentInput struct {
	Name               string       `json:"name"`
	Discipline         string       `json:"discipline"`
	Format             string       `json:"format"`
	City               string       `json:"city"`
	Venue              string       `json:"venue"`
	ShortDescription   string       `json:"shortDescription"`
	Description        string       `json:"description"`
	StartAt            FlexTime     `json:"startAt"`
	EndAt              FlexTime     `json:"endAt"`
	RegistrationEndsAt *FlexTime    `json:"registrationEndsAt"`
	ImageURL           string       `json:"imageUrl"`
	Rules              []string     `json:"rules"`
	TeamSize           int          `json:"teamSize"`
	MaxTeams           int          `json:"maxTeams"`
	OrganizerName      string       `json:"organizerName"`
	OrganizerURL       string       `json:"organizerUrl"`
	Prize              string       `json:"prize"`
	History            string       `json:"history"`
	WinnerTeamID       *ID          `json:"winnerTeamId"`
	Stages             []StageInput `json:"stages"`
	Gallery            []string     `json:"gallery"`
}

type FeedbackInput struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Topic   string `json:"topic"`
	Message string `json:"message"`
}

type StageInput struct {
	Position    int       `json:"position"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	StartAt     *FlexTime `json:"startAt"`
	EndAt       *FlexTime `json:"endAt"`
}

func (s StageInput) ToStage() Stage {
	st := Stage{Position: s.Position, Title: s.Title, Description: s.Description}
	if s.StartAt != nil && !s.StartAt.IsZero() {
		t := s.StartAt.Time
		st.StartAt = &t
	}
	if s.EndAt != nil && !s.EndAt.IsZero() {
		t := s.EndAt.Time
		st.EndAt = &t
	}
	return st
}
