package config

import (
	"fmt"
	"strconv"
)

// Codes of FieldError. Hosts can depend on them.
const (
	CodeRequired     = "required"
	CodeBelowMinimum = "below_minimum"
	CodeAboveMaximum = "above_maximum"
	CodeOutOfRange   = "out_of_range"
	CodeInvalid      = "invalid"
	CodeTestnetOnly  = "testnet_only"
)

// FieldError identifies the setting that Validate rejected and the reason. It
// never contains the rejected value, so it is always safe to log.
//
// Field uses the names of Settings, such as P2P.Port. Limit is the accepted
// limit, a range such as 1-65535, or the name of the setting that imposes it.
// It is empty if there is none.
type FieldError struct {
	Field, Code, Limit string
	Message            string
}

// Error returns the fixed description.
func (e *FieldError) Error() string { return e.Message }

// belowMinimum reports a value under its lowest limit.
func belowMinimum(field string, minimum uint64) error {
	return &FieldError{Field: field, Code: CodeBelowMinimum, Limit: strconv.FormatUint(minimum, 10), Message: fmt.Sprintf("%s must be at least %d", field, minimum)}
}

// outOfRange reports a value outside two limits.
func outOfRange(field string, minimum, maximum uint64) error {
	return &FieldError{Field: field, Code: CodeOutOfRange, Limit: fmt.Sprintf("%d-%d", minimum, maximum), Message: fmt.Sprintf("%s out of range", field)}
}

// related reports a value that does not fit with another setting.
func related(field, code, other string) error {
	relation := "not exceed"
	if code == CodeBelowMinimum {
		relation = "reach"
	}
	return &FieldError{Field: field, Code: code, Limit: other, Message: fmt.Sprintf("%s must %s the limit set by %s", field, relation, other)}
}
