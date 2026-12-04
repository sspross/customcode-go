package web

import (
	_ "embed"
	"html/template"
	"net/http"
)

const unbuiltStatement = "This customcode binary was built without the web interface.\n" +
	"Build it with `make build`, which builds the SPA first and embeds it (go build -tags " + BuildTag + ").\n"

//go:embed base.html
var basePage string

//go:embed app.html
var appPageBlocks string

func (b *Bundle) MustPage(blocks string) *template.Template {
	base := template.New("base.html").Funcs(template.FuncMap{
		"stylesheets": b.Stylesheets,
		"scripts":     b.Scripts,
	})
	return template.Must(template.Must(base.Parse(basePage)).Parse(blocks))
}

func (b *Bundle) AppPage() http.Handler {
	if !b.IsBuilt() {
		return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			headers := writer.Header()
			headers.Set("Content-Type", "text/plain; charset=utf-8")
			headers.Set("Cache-Control", "no-store")
			writer.WriteHeader(http.StatusServiceUnavailable)
			_, _ = writer.Write([]byte(unbuiltStatement))
		})
	}
	page := b.MustPage(appPageBlocks)
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		headers := writer.Header()
		headers.Set("Content-Type", "text/html; charset=utf-8")
		headers.Set("Cache-Control", "no-cache")
		_ = page.Execute(writer, nil)
	})
}
