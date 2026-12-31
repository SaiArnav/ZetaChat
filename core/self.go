package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"
)

// SelfKind says how one thing about the user is changed.
type SelfKind int

const (
	SelfText   SelfKind = iota // written
	SelfChoice                 // one of Choices
	SelfPhoto                  // a file; Value is "" without a photo
)

// SelfField is one thing about the user that the service lets them change: a
// name, a photo, or who may see something.
type SelfField struct {
	ID      string
	Label   string
	Value   string
	Kind    SelfKind
	Privacy bool // it belongs with privacy, not with the profile
	Least   int  // characters, for text
	Most    int
	Choices []SelfOption
	Note    string // what the user should know before changing it
}

type SelfOption struct{ Value, Label string }

// Shown is the value in words.
func (f SelfField) Shown() string {
	for _, o := range f.Choices {
		if o.Value == f.Value {
			return o.Label
		}
	}
	if f.Kind == SelfPhoto && f.Value != "" {
		return "set"
	}
	return f.Value
}

// Check refuses a value before the service is bothered.
func (f SelfField) Check(v string) error {
	switch n := utf8.RuneCountInString(v); {
	case f.Kind == SelfChoice && !slices.ContainsFunc(f.Choices, func(o SelfOption) bool { return o.Value == v }):
		return errors.New("this is not one of the choices")
	case f.Kind == SelfText && n < f.Least:
		if f.Least == 1 {
			return errors.New("it cannot be empty")
		}
		return fmt.Errorf("at least %d characters", f.Least)
	case f.Kind == SelfText && n > f.Most:
		return fmt.Errorf("at most %d characters, this has %d", f.Most, n)
	}
	return nil
}

// SelfEditor is a service where the user can change their own profile and
// privacy from ZetaChat.
type SelfEditor interface {
	Profile(ctx context.Context) ([]SelfField, error)
	// SetProfile changes one field. For a photo, value is a file, "" removes it.
	SetProfile(ctx context.Context, id, value string) error
}
