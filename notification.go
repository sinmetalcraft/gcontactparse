package gcontactparse

import "time"

// ParsedNotification is the structured result of parsing a Google Cloud notification email.
type ParsedNotification struct {
	MessageID       string         `json:"messageId,omitempty"`
	Subject         string         `json:"subject"`
	CleanSubject    string         `json:"cleanSubject,omitempty"`
	From            string         `json:"from,omitempty"`
	Date            time.Time      `json:"date"`
	Language        string         `json:"language,omitempty"`
	Category        Category       `json:"category"`
	Categories      []Category     `json:"categories,omitempty"`
	CategorySource  string         `json:"categorySource,omitempty"`
	SubjectTags     []string       `json:"subjectTags,omitempty"`
	IsReminder      bool           `json:"isReminder,omitempty"`
	IsCorrection    bool           `json:"isCorrection,omitempty"`
	Content         Content        `json:"content"`
	Projects        []string       `json:"projects"`
	ProjectGroups   []ProjectGroup `json:"projectGroups,omitempty"`
	BillingAccounts []string       `json:"billingAccounts,omitempty"`
}

// Content contains structured content extracted from the email body.
type Content struct {
	Summary           string   `json:"summary,omitempty"`
	WhatYouNeedToKnow string   `json:"whatYouNeedToKnow,omitempty"`
	WhatYouNeedToDo   string   `json:"whatYouNeedToDo,omitempty"`
	Deadlines         []string `json:"deadlines,omitempty"`
	Body              string   `json:"body"`
	Links             []string `json:"links,omitempty"`
}

// ProjectGroup represents a named subgroup of affected projects
// (e.g. projects grouped by model name such as "Gemini 2.5 Flash").
type ProjectGroup struct {
	Name     string   `json:"name"`
	Projects []string `json:"projects"`
}
