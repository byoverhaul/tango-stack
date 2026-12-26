package mail

import (
	"bytes"
	_ "embed"
	htmltemplate "html/template"
	texttemplate "text/template"
)

//go:embed templates/email_verification.txt.tmpl
var emailVerificationTextTemplate string

//go:embed templates/email_verification.html.tmpl
var emailVerificationHTMLTemplate string

var (
	emailVerificationTextTmpl = texttemplate.Must(texttemplate.New("email-verification.txt").Parse(emailVerificationTextTemplate))
	emailVerificationHTMLTmpl = htmltemplate.Must(htmltemplate.New("email-verification.html").Parse(emailVerificationHTMLTemplate))
)

type EmailVerification struct {
	Username string
	Email    string
	URL      string
}

func (m EmailVerification) Envelope() Envelope {
	return Envelope{
		To:      []Address{{Name: m.Username, Address: m.Email}},
		Subject: "Verify your email",
	}
}

func (m EmailVerification) Content() (Content, error) {
	data := struct {
		Username string
		URL      string
	}{Username: m.Username, URL: m.URL}

	var textBuf bytes.Buffer
	if err := emailVerificationTextTmpl.Execute(&textBuf, data); err != nil {
		return Content{}, err
	}

	var htmlBuf bytes.Buffer
	if err := emailVerificationHTMLTmpl.Execute(&htmlBuf, data); err != nil {
		return Content{}, err
	}

	return Content{Text: textBuf.String(), HTML: htmlBuf.String()}, nil
}

func (EmailVerification) Attachments() []Attachment { return nil }
