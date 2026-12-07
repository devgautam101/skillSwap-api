package validator

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	playground "github.com/go-playground/validator/v10"
)

var (
	usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,30}$`)
	otpPattern      = regexp.MustCompile(`^[0-9]{6}$`)
)

type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string { return "request validation failed" }

type Validator struct {
	validate *playground.Validate
}

func New() (*Validator, error) {
	v := playground.New()
	v.RegisterTagNameFunc(func(field reflect.StructField) string {
		name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
		if name == "-" {
			return ""
		}
		if name == "" {
			return field.Name
		}
		return name
	})

	validations := map[string]playground.Func{
		"username":        func(fl playground.FieldLevel) bool { return usernamePattern.MatchString(fl.Field().String()) },
		"strong_password": func(fl playground.FieldLevel) bool { return strongPassword(fl.Field().String()) },
		"otp_code":        func(fl playground.FieldLevel) bool { return otpPattern.MatchString(fl.Field().String()) },
		"skill_level":     oneOf("beginner", "intermediate", "advanced", "expert"),
		"post_type":       oneOf("offer", "request"),
		"account_status":  oneOf("active", "suspended", "pending_deletion"),
		"user_role":       oneOf("user", "admin"),
	}
	for tag, fn := range validations {
		if err := v.RegisterValidation(tag, fn); err != nil {
			return nil, fmt.Errorf("register %s validator: %w", tag, err)
		}
	}
	return &Validator{validate: v}, nil
}

func (v *Validator) Validate(value any) error {
	if err := v.validate.Struct(value); err != nil {
		var validationErrors playground.ValidationErrors
		if !errors.As(err, &validationErrors) {
			return err
		}
		fields := make(map[string]string, len(validationErrors))
		for _, fieldErr := range validationErrors {
			name := fieldErr.Field()
			fields[name] = messageForTag(fieldErr.Tag())
		}
		return &ValidationError{Fields: fields}
	}
	return nil
}

func strongPassword(password string) bool {
	if length := utf8.RuneCountInString(password); length < 8 || length > 72 {
		return false
	}
	var upper, lower, digit bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	return upper && lower && digit
}

func oneOf(values ...string) playground.Func {
	allowed := make(map[string]struct{}, len(values))
	for _, value := range values {
		allowed[value] = struct{}{}
	}
	return func(fl playground.FieldLevel) bool {
		_, ok := allowed[fl.Field().String()]
		return ok
	}
}

func messageForTag(tag string) string {
	switch tag {
	case "required":
		return "is required"
	case "email":
		return "must be a valid email address"
	case "min":
		return "is shorter than the minimum length"
	case "max":
		return "is longer than the maximum length"
	case "username":
		return "must be 3-30 lowercase letters, numbers, or underscores"
	case "strong_password":
		return "must be 8-72 characters and contain uppercase, lowercase, and a digit"
	case "otp_code":
		return "must be exactly 6 digits"
	case "skill_level", "post_type", "account_status", "user_role", "oneof":
		return "has an unsupported value"
	case "uuid4":
		return "must be a valid UUID"
	case "gt", "gte", "lt", "lte":
		return "is outside the allowed range"
	default:
		return "is invalid"
	}
}
