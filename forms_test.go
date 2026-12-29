package main

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type formFixture struct{ posts atomic.Int32 }

func (f *formFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	html := `<!doctype html><title>Test company</title><form action="/contact" method="post"><label>Full name<input name="name" required></label><label>Phone<input type="tel" name="phone" required></label><label>Message<textarea name="message"></textarea></label><button>Contact sales</button></form>`
	typ := "text/html"
	if r.URL.Path == "/dynamic" {
		html = strings.Replace(html, "method=\"post\"", "method=\"get\"", 1) + `<script>document.querySelector('form').addEventListener('submit',e=>{e.preventDefault();fetch('/contact',{method:'POST',body:new URLSearchParams(new FormData(e.target))}).catch(()=>{})})</script>`
	}
	if r.Method == "POST" {
		f.posts.Add(1)
		if r.URL.Path != "/contact" || r.FormValue("name") != "Test Only" || r.FormValue("phone") != "5550100" {
			panic("wrong payload")
		}
		html = `{"success":true,"submission_id":"test123"}`
		typ = "application/json"
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(html)), Header: http.Header{"Content-Type": []string{typ}}, Request: r}, nil
}
func TestCapturePreviewSend(t *testing.T) {
	if os.Getenv("CHECK_CHROME") == "" {
		t.Skip()
	}
	old := web.Transport
	fixture := &formFixture{}
	web.Transport = fixture
	defer func() { web.Transport = old }()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	j := job{Mode: "capture", Site: "https://example.org/"}
	for _, path := range []string{"", "dynamic"} {
		fixture.posts.Store(0)
		j = job{Mode: "capture", Site: "https://example.org/" + path}
		a := collect(ctx, j, nil)
		if a.Before == "" || a.Fingerprint == "" {
			t.Fatalf("capture %v %v %s", a.Error, a.Issues, a.Meta)
		}
		j.Mode = "preview"
		j.Fingerprint = a.Fingerprint
		j.Values = []string{"Test Only", "5550100", "hello"}
		b := collect(ctx, j, nil)
		if b.After == "" || len(b.Issues) > 0 || b.After == b.Before || fixture.posts.Load() != 0 {
			t.Fatalf("preview %v %v %s", b.Error, b.Issues, b.Meta)
		}
		j.Mode = "send"
		j.Seal = b.Seal
		c := collect(ctx, j, func() error { return nil })
		if c.Signals["receipt"] != "test123" || fixture.posts.Load() != 1 {
			t.Fatalf("send %v %v %v", c.Error, c.Issues, c.Signals)
		}
		j.Fingerprint = "stale"
		collect(ctx, j, nil)
		if fixture.posts.Load() != 1 {
			t.Fatal("sent stale form")
		}
	}
}
func TestSignals(t *testing.T) {
	if receipt(200, "text/html", []byte("<h1>Thank you</h1>"))["confirmation"] != "" {
		t.Fatal("generic page")
	}
	if receipt(200, "application/json", []byte(`{"success":false}`))["error"] != "true" {
		t.Fatal("false success")
	}
}
