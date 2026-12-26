package scaffold

import (
	"bytes"
	"fmt"
	"text/template"
)

type renderData struct {
	Name     string
	Title    string
	Module   string
	Features Features
}

type renderedFile struct {
	path    string
	content string
}

func renderTextTemplate(name, src string, data renderData) (string, error) {
	tmpl, err := template.New(name).Delims("<%", "%>").Parse(src)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %w", name, err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("execute template %s: %w", name, err)
	}

	return buf.String(), nil
}

// dynamicFiles returns all files whose contents depend on selected features.
// These override matching paths from _template or add new generated files.
func dynamicFiles(data renderData) ([]renderedFile, error) {
	var all []renderedFile

	rootFiles, err := renderRootFiles(data)
	if err != nil {
		return nil, err
	}

	all = append(all, rootFiles...)

	backendFiles, err := renderBackendFiles(data)
	if err != nil {
		return nil, err
	}

	all = append(all, backendFiles...)

	frontendFiles, err := renderFrontendFiles(data)
	if err != nil {
		return nil, err
	}

	all = append(all, frontendFiles...)

	return all, nil
}
