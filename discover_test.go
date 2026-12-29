package main

import (
	"context"
	"github.com/PuerkitoBio/goquery"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestRules(t *testing.T) {
	for _, v := range []string{"127.0.0.1", "192.168.1.3", "169.254.169.254", "10.1.1.1", "::1", "100.64.2.1"} {
		if public(netip.MustParseAddr(v)) {
			t.Fatal(v)
		}
	}
	u, _ := url.Parse("https://www.example.com/contact/")
	for _, tc := range []struct{ html, kind, state string }{
		{"<input type=email><textarea></textarea><select><option>Potential Partner</option></select>", "partner", "found"},
		{"<input type=email><textarea></textarea>", "contact", "found"},
		{"<input type=email><input name=monthly_volume>Monthly volume", "sales", "review"},
		{"Subscribe to newsletter<input type=email><textarea></textarea>", "", ""},
	} {
		d, _ := goquery.NewDocumentFromReader(strings.NewReader("<form>" + tc.html + "</form>"))
		r, _ := classify(d, u)
		if r.Kind != tc.kind || r.State != tc.state {
			t.Fatal(tc, r)
		}
	}
}
func TestEmbeddedContact(t *testing.T) {
	frame, _ := goquery.NewDocumentFromReader(strings.NewReader(`<iframe src="https://a.infusionsoft.com/app/form/test"></iframe>`))
	page, _ := url.Parse("https://example.com/contact-us/")
	if r, _ := classify(frame, page); r.State != "review" {
		t.Fatal(r)
	}
	u, _ := url.Parse("https://example.com/contact-us-1")
	for _, html := range []string{"<div id='hubspot-contact-form'></div>", "<script class='sqs-form-block-context'></script>"} {
		d, _ := goquery.NewDocumentFromReader(strings.NewReader(html))
		r, _ := classify(d, u)
		if r.State != "review" || r.URL != u.String() {
			t.Fatal(r)
		}
	}
}
func TestAlternativeChannels(t *testing.T) {
	multi, _ := goquery.NewDocumentFromReader(strings.NewReader(`<p><a href="mailto:info@example.com">info</a><br>Partnerships: <a href="mailto:biz@example.com">biz</a></p>`))
	m := map[string]int{}
	base, _ := url.Parse("https://example.com")
	channels(multi, base, m)
	if m["公开邮箱 info@example.com"] != 1 || m["合作邮箱 biz@example.com"] != 5 {
		t.Fatal(m)
	}
	u, _ := url.Parse("https://example.com/contact")
	d, _ := goquery.NewDocumentFromReader(strings.NewReader(`<p>Partnerships: <a href="mailto:biz@example.com?subject=Test">contact</a></p><iframe src="https://calendly.com/example"></iframe><iframe src="https://test.wufoo.com/embed/form"></iframe>`))
	out := map[string]int{}
	channels(d, u, out)
	r, _ := classify(d, u)
	if out["合作邮箱 biz@example.com"] != 5 || len(out) != 2 || r.State != "review" {
		t.Fatal(out, r)
	}
}
func TestRender(t *testing.T) {
	if os.Getenv("CHECK_CHROME") == "" {
		t.Skip("opt-in browser test")
	}
	u, _ := url.Parse("https://example.com/contact/")
	html, e := renderPage(context.Background(), u, []byte("<html><body><script>document.body.innerHTML='<form><input type=email><textarea></textarea></form>'</script></body></html>"))
	if e != nil || !strings.Contains(html, "<form>") {
		t.Fatal(e, html)
	}
}
