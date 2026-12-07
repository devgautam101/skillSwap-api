package mailer

import (
	"bytes"
	"fmt"
	"html/template"
)

var otpTemplate = template.Must(template.New("otp").Parse(`
<!doctype html><html><body>
<p>Hello {{.Username}},</p>
<p>{{.Purpose}}:</p>
<p style="font-size:24px;font-weight:bold;letter-spacing:4px">{{.OTP}}</p>
<p>This code expires soon. If you did not request it, you can ignore this email.</p>
</body></html>`))

var noticeTemplate = template.Must(template.New("notice").Parse(`
<!doctype html><html><body><p>Hello {{.Username}},</p><p>{{.Message}}</p></body></html>`))

type otpTemplateData struct {
	Username string
	Purpose  string
	OTP      string
}

type noticeTemplateData struct {
	Username string
	Message  string
}

func renderOTPEmail(username, otp, purpose string) (string, string, error) {
	var body bytes.Buffer
	if err := otpTemplate.Execute(&body, otpTemplateData{Username: username, Purpose: purpose, OTP: otp}); err != nil {
		return "", "", fmt.Errorf("render OTP email: %w", err)
	}
	return body.String(), fmt.Sprintf("Hello %s,\n\n%s: %s\n", username, purpose, otp), nil
}

func renderNoticeEmail(username, subject, message string) (string, string, error) {
	var body bytes.Buffer
	if err := noticeTemplate.Execute(&body, noticeTemplateData{Username: username, Message: message}); err != nil {
		return "", "", fmt.Errorf("render %q email: %w", subject, err)
	}
	return body.String(), fmt.Sprintf("Hello %s,\n\n%s\n", username, message), nil
}
