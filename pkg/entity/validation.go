package entity

import (
	"strings"
	"unicode/utf8"

	"github.com/henok321/knobel-manager-service/pkg/apperror"
)

const (
	MaxNameLength     = 255
	MinTeamSize       = 1
	MaxTeamSize       = 20
	MinTableSize      = 1
	MaxTableSize      = 20
	MinNumberOfRounds = 1
	MaxNumberOfRounds = 50
)

func ValidateName(name string) error {
	if length := utf8.RuneCountInString(name); length < 1 || length > MaxNameLength {
		return apperror.ErrInvalidName
	}

	// Postgres rejects a NUL in text (SQLSTATE 22021), which would surface as a 500.
	if strings.ContainsRune(name, 0) {
		return apperror.ErrInvalidName
	}

	return nil
}

func ValidateGameConfig(name string, teamSize, tableSize, numberOfRounds int) error {
	if err := ValidateName(name); err != nil {
		return err
	}

	if teamSize < MinTeamSize || teamSize > MaxTeamSize ||
		tableSize < MinTableSize || tableSize > MaxTableSize ||
		numberOfRounds < MinNumberOfRounds || numberOfRounds > MaxNumberOfRounds {
		return apperror.ErrInvalidGameConfig
	}

	return nil
}
