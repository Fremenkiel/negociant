package ui

import (
	"bytes"
	"encoding/json"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/fremenkiel/negociant/internal/ui/viewmodels"
	"github.com/fremenkiel/negociant/ui"
)

// Every page file defines "content", so each page gets its own template set.
// The layouts and the components are parsed once and cloned per page.
type Renderer struct {
	pages map[string]*template.Template
}

func NewRenderer() *Renderer {
	base := template.Must(template.New("").ParseFS(ui.Files, "html/layouts/*.html", "html/components/*.html"))

	files, err := fs.Glob(ui.Files, "html/pages/*.html")
	if err != nil {
		panic(err)
	}

	pages := make(map[string]*template.Template, len(files))
	for _, file := range files {
		name := strings.TrimSuffix(path.Base(file), ".html")
		pages[name] = template.Must(template.Must(base.Clone()).ParseFS(ui.Files, file))
	}

	return &Renderer{pages: pages}
}

// Renders the full document of a page.
func (r *Renderer) RenderPage(w http.ResponseWriter, page string, data any) error {
	return r.RenderFragment(w, page, "base", data)
}

// Renders one fragment of a page file.
func (r *Renderer) RenderFragment(w http.ResponseWriter, page, name string, data any) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	tmpl, ok := r.pages[page]
	if !ok {
		return fs.ErrNotExist
	}

	var buf bytes.Buffer

	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return err
	}

	_, err := buf.WriteTo(w)
	return err
}

// An htmx request that is not boosted only needs the fragment.
// A normal request, a boosted request and a history restore need the full page.
// A request that targets #main also needs the full page, because htmx selects #main from it.
// See Location.
func IsFragment(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true" &&
		r.Header.Get("HX-Boosted") != "true" &&
		r.Header.Get("HX-Target") != "main"
}

// Sends the browser to another page.
// htmx loads the full page from the HX-Redirect header. HX-Location is not used,
// because its request looks like a fragment request and the page would lose its layout.
// A form without JavaScript follows the 303 redirect.
func Redirect(w http.ResponseWriter, r *http.Request, url string) {
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", url)
		w.WriteHeader(http.StatusOK)
		return
	}

	http.Redirect(w, r, url, http.StatusSeeOther)
}

// Sends the browser to another page and shows a toast there.
// htmx loads the page from the HX-Location header into #main, so the layout stays.
// htmx drops the body of a response with HX-Location, so the toast can not be a fragment.
// It goes in the HX-Trigger header instead, and app.js shows it.
// A form without JavaScript follows the 303 redirect, without a toast.
func Location(w http.ResponseWriter, r *http.Request, url string, toast viewmodels.Flash) error {
	if r.Header.Get("HX-Request") != "true" {
		http.Redirect(w, r, url, http.StatusSeeOther)
		return nil
	}

	location, err := json.Marshal(location{
		Path: url,
		Target: "#main",
		Select: "#main",
		Swap: "outerHTML",
	})
	if err != nil {
		return err
	}

	trigger, err := json.Marshal(trigger{Toast: toast})
	if err != nil {
		return err
	}

	w.Header().Set("HX-Location", string(location))
	w.Header().Set("HX-Trigger", string(trigger))
	w.WriteHeader(http.StatusOK)

	return nil
}

// The HX-Location header. The target, the select and the swap
// are the same as on the forms that swap #main.
type location struct {
	Path		string	`json:"path"`
	Target	string	`json:"target"`
	Select	string	`json:"select"`
	Swap		string	`json:"swap"`
}

// The HX-Trigger header. htmx fires one event per key, here the "toast" event.
type trigger struct {
	Toast	viewmodels.Flash	`json:"toast"`
}
