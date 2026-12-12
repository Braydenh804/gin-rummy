package web

import (
	"bytes"
	"html/template"
	"strings"
	"testing"
)

type page struct {
	Open  bool
	Error string
}

func TestSetupAndLoginTemplates(t *testing.T) {
	setup := mustParse(t, "setup.html")
	login := mustParse(t, "login.html")
	rawErr := `<script>alert("x")</script>`

	open := execute(t, setup, page{Open: true})
	form := formHTML(t, open)
	if !strings.Contains(form, `method="POST"`) || !strings.Contains(form, `action="/setup"`) {
		t.Fatalf("open setup form: %s", form)
	}
	if !strings.Contains(form, `name="username"`) || !strings.Contains(form, `name="password"`) {
		t.Fatalf("open setup fields: %s", form)
	}

	closed := execute(t, setup, page{Open: false})
	if !strings.Contains(closed, "Setup is closed.") || !strings.Contains(closed, `href="/login"`) {
		t.Fatalf("closed setup: %s", closed)
	}
	if strings.Contains(closed, `name="username"`) || strings.Contains(closed, `name='username'`) || strings.Contains(closed, "<input") || strings.Contains(closed, "<form") {
		t.Fatal("closed setup page contains an input named username")
	}

	openErr := execute(t, setup, page{Open: true, Error: rawErr})
	assertEscaped(t, openErr, rawErr)
	if !strings.Contains(openErr, `name="username"`) {
		t.Fatal("error case dropped the setup form")
	}

	closedErr := execute(t, setup, page{Open: false, Error: rawErr})
	assertEscaped(t, closedErr, rawErr)
	if !strings.Contains(closedErr, "Setup is closed.") || !strings.Contains(closedErr, `href="/login"`) {
		t.Fatalf("closed error: %s", closedErr)
	}
	if strings.Contains(closedErr, `name="username"`) || strings.Contains(closedErr, "<input") {
		t.Fatal("closed setup page contains an input named username")
	}

	loginPage := execute(t, login, page{})
	loginForm := formHTML(t, loginPage)
	if !strings.Contains(loginForm, `method="POST"`) || !strings.Contains(loginForm, `action="/login"`) {
		t.Fatalf("login form: %s", loginForm)
	}
	if !strings.Contains(loginForm, `name="username"`) || !strings.Contains(loginForm, `name="password"`) {
		t.Fatalf("login fields: %s", loginForm)
	}
	if strings.Contains(strings.ToLower(loginPage), "register") || strings.Contains(loginPage, "/setup") || strings.Contains(strings.ToLower(loginPage), "sign up") {
		t.Fatal("login page has a registration link")
	}

	loginErr := execute(t, login, page{Error: rawErr})
	assertEscaped(t, loginErr, rawErr)
	if !strings.Contains(loginErr, `action="/login"`) {
		t.Fatal("error case dropped the login form")
	}
}

func mustParse(t *testing.T, name string) *template.Template {
	t.Helper()
	tmpl, err := template.ParseFiles(name)
	if err != nil {
		t.Fatal(err)
	}
	return tmpl
}

func execute(t *testing.T, tmpl *template.Template, data page) string {
	t.Helper()
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func formHTML(t *testing.T, body string) string {
	t.Helper()
	start := strings.Index(body, "<form")
	end := strings.Index(body, "</form>")
	if start < 0 || end < 0 || end < start {
		t.Fatalf("form missing: %s", body)
	}
	return body[start : end+len("</form>")]
}

func assertEscaped(t *testing.T, body, raw string) {
	t.Helper()
	if strings.Contains(body, raw) || strings.Contains(body, "<script>") {
		t.Fatal("template did not escape the error")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("escaped error missing")
	}
}
