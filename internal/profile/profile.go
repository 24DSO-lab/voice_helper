package profile

import (
	"errors"
	"strings"
	"unicode/utf8"
)

const MaxFieldBytes = 100 * 1024

// Profile contains the candidate-provided resume and target vacancy text.
// It is local application data and must not be logged.
type Profile struct {
	ResumeText  string `json:"resumeText"`
	VacancyText string `json:"vacancyText"`
	UpdatedAt   string `json:"updatedAt,omitempty"`
}

type Store interface {
	Get() (Profile, error)
	Save(Profile) error
	Clear() error
}

func (p Profile) Validate() error {
	if !utf8.ValidString(p.ResumeText) || !utf8.ValidString(p.VacancyText) {
		return errors.New("profile text must be valid UTF-8")
	}
	if len(p.ResumeText) > MaxFieldBytes {
		return errors.New("resume text exceeds the 100 KB limit")
	}
	if len(p.VacancyText) > MaxFieldBytes {
		return errors.New("vacancy text exceeds the 100 KB limit")
	}
	return nil
}

func (p Profile) Empty() bool {
	return strings.TrimSpace(p.ResumeText) == "" && strings.TrimSpace(p.VacancyText) == ""
}
