package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
)

// Only observe outbound requests after the browser has been disconnected.
// Never replay arbitrary traffic, cookies, authorization headers or tokens.
type draft struct{ URL, Type, Body string }
type trapKey struct{}
type postTrap struct {
	sync.Mutex
	armed      bool
	candidates []draft
}

func (t *postTrap) arm() { t.Lock(); defer t.Unlock(); t.armed = true }
func (t *postTrap) observe(ev *fetch.EventRequestPaused) {
	t.Lock()
	defer t.Unlock()
	if !t.armed || len(t.candidates) > 1 || (ev.ResourceType != network.ResourceTypeXHR && ev.ResourceType != network.ResourceTypeFetch) {
		return
	}
	d := draft{URL: ev.Request.URL}
	for k, v := range ev.Request.Headers {
		if strings.EqualFold(k, "Content-Type") {
			d.Type = strings.TrimSpace(strings.ToLower(strings.Split(fmt.Sprint(v), ";")[0]))
		}
	}
	if len(ev.Request.PostDataEntries) == 1 {
		b, err := base64.StdEncoding.DecodeString(ev.Request.PostDataEntries[0].Bytes)
		if err == nil && len(b) < 32000 {
			d.Body = string(b)
		}
	}
	t.candidates = append(t.candidates, d)
}
func (t *postTrap) valid(site string, pairs [][2]string) (draft, error) {
	t.Lock()
	defer t.Unlock()
	invalid := errors.New("unverified payload")
	if len(t.candidates) != 1 || len(pairs) == 0 {
		return draft{}, invalid
	}
	d := t.candidates[0]
	u, err := url.Parse(d.URL)
	origin, _ := url.Parse(site)
	if err != nil || !safe(u) || u.Scheme != "https" || origin.Scheme != "https" || cleanURL(u) != d.URL || u.Host != origin.Host || !rx("contact|inquir|message|sendmail|lead|form|callback|demo|quote").MatchString(u.Path) || rx("login|subscribe|payment|checkout|account|register|auth|delete|track|transfer").MatchString(u.Path) {
		return draft{}, invalid
	}
	expected := url.Values{}
	for _, p := range pairs {
		if p[0] == "" || expected.Has(p[0]) {
			return draft{}, invalid
		}
		expected.Set(p[0], p[1])
	}
	switch d.Type {
	case "application/x-www-form-urlencoded":
		values, e := url.ParseQuery(d.Body)
		if e != nil || values.Encode() != expected.Encode() {
			return draft{}, invalid
		}
		d.Body = values.Encode()
	case "application/json":
		var values map[string]string
		if json.Unmarshal([]byte(d.Body), &values) != nil || len(values) != len(expected) {
			return draft{}, invalid
		}
		for k, v := range values {
			if !expected.Has(k) || expected.Get(k) != v {
				return draft{}, invalid
			}
		}
		b, _ := json.Marshal(values)
		d.Body = string(b)
	default:
		return draft{}, invalid
	}
	return d, nil
}
