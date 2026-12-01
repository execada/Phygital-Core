package model

import "time"

type StatsCards struct {
	NewUsers             int `json:"newUsers"`
	Teams                int `json:"teams"`
	Tournaments          int `json:"tournaments"`
	Applications         int `json:"applications"`
	ApprovedApplications int `json:"approvedApplications"`
	Invitations          int `json:"invitations"`
	Feedback             int `json:"feedback"`
	AdminActions         int `json:"adminActions"`
}

type StatsPoint struct {
	Date        string `json:"date"`
	Users       int    `json:"users"`
	Teams       int    `json:"teams"`
	Invitations int    `json:"invitations"`
	Feedback    int    `json:"feedback"`
	Activity    int    `json:"activity"`
}

type Stats struct {
	Period string       `json:"period"`
	From   time.Time    `json:"from"`
	To     time.Time    `json:"to"`
	Cards  StatsCards   `json:"cards"`
	Chart  []StatsPoint `json:"chart"`
}
