package handler

import (
	"html/template"
	"log"
	"net/http"
)

var pageTemplate = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>{{.Title}} · GitHub Release Notifier</title>
    <style>
        body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, Helvetica, Arial, sans-serif; background: #f6f8fa; color: #24292f; display: flex; justify-content: center; align-items: center; min-height: 100vh; margin: 0; }
        main { background: #fff; padding: 32px; border-radius: 8px; box-shadow: 0 4px 12px rgba(0,0,0,0.1); max-width: 400px; text-align: center; }
        h1 { font-size: 24px; margin: 0 0 12px; }
        p { color: #57606a; margin: 0 0 24px; }
        a { color: #0969da; }
    </style>
</head>
<body>
<main>
    <h1>{{.Title}}</h1>
    <p>{{.Text}}</p>
    <a href="/">Follow another repository</a>
</main>
</body>
</html>
`))

// writePage answers people who open a link from an email in the browser.
func writePage(w http.ResponseWriter, status int, title, text string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := pageTemplate.Execute(w, struct{ Title, Text string }{title, text}); err != nil {
		log.Printf("Error writing page: %v", err)
	}
}
