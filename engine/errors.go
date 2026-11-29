package engine

import (
	"errors"
)

// InvalidInput reports missing, malformed, or contradictory source evidence.
// Diagnostics contain field/rule names, never authentication or account values.
type InvalidInput struct {
	Field  string
	Reason string
}

func (e *InvalidInput) Error() string {
	if e.Field == "" {
		return "invalid input: " + e.Reason
	}
	return "invalid input " + e.Field + ": " + e.Reason
}

// UnsupportedRule reports conditions whose behavior is not established or
// implemented. It must never be replaced by an approximate successful result.
type UnsupportedRule struct {
	Rule   string
	Reason string
}

func (e *UnsupportedRule) Error() string {
	if e.Rule == "" {
		return "unsupported rule: " + e.Reason
	}
	return "unsupported rule " + e.Rule + ": " + e.Reason
}

func IsInvalidInput(err error) bool {
	var target *InvalidInput
	return errors.As(err, &target)
}

func IsUnsupportedRule(err error) bool {
	var target *UnsupportedRule
	return errors.As(err, &target)
}

func invalid(field, reason string) error {
	return &InvalidInput{Field: field, Reason: reason}
}

func unsupported(rule, reason string) error {
	return &UnsupportedRule{Rule: rule, Reason: reason}
}
