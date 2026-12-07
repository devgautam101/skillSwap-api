package validator

import (
	"errors"
	"testing"
)

func TestValidationUsesJSONFieldNamesAndCustomRules(t *testing.T) {
	v, err := New()
	if err != nil {
		t.Fatal(err)
	}
	request := struct {
		Username string `json:"username" validate:"required,username"`
		Password string `json:"new_password" validate:"required,strong_password"`
		OTP      string `json:"otp" validate:"required,otp_code"`
	}{
		Username: "Bad Name",
		Password: "weak",
		OTP:      "12x",
	}

	err = v.Validate(request)
	var validationErr *ValidationError
	if !errors.As(err, &validationErr) {
		t.Fatalf("expected ValidationError, got %v", err)
	}
	for _, field := range []string{"username", "new_password", "otp"} {
		if _, ok := validationErr.Fields[field]; !ok {
			t.Errorf("missing JSON field name %q in validation errors: %#v", field, validationErr.Fields)
		}
	}
}
