package mail

import (
	"bytes"
	_ "embed"
	htmltemplate "html/template"
	texttemplate "text/template"
)

//go:embed templates/welcome.txt.tmpl
var welcomeTextTemplate string

//go:embed templates/welcome.html.tmpl
var welcomeHTMLTemplate string

var (
	welcomeTextTmpl = texttemplate.Must(texttemplate.New("welcome.txt").Parse(welcomeTextTemplate))
	welcomeHTMLTmpl = htmltemplate.Must(htmltemplate.New("welcome.html").Parse(welcomeHTMLTemplate))
)

type Welcome struct {
	Username string
	Email    string
}

func (m Welcome) Envelope() Envelope {
	return Envelope{
		To:      []Address{{Name: m.Username, Address: m.Email}},
		Subject: "Welcome!",
	}
}

func (m Welcome) Content() (Content, error) {
	data := struct {
		Username string
	}{Username: m.Username}

	var textBuf bytes.Buffer
	if err := welcomeTextTmpl.Execute(&textBuf, data); err != nil {
		return Content{}, err
	}

	var htmlBuf bytes.Buffer
	if err := welcomeHTMLTmpl.Execute(&htmlBuf, data); err != nil {
		return Content{}, err
	}

	return Content{Text: textBuf.String(), HTML: htmlBuf.String()}, nil
}

func (Welcome) Attachments() []Attachment { return nil }
