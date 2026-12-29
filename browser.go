package main

import (
	"context"
	"encoding/base64"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/fetch"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// Render the public HTML in a fresh profile, with no direct browser network.
// Serve GET resources through the same IP-checked transport. Never send form data.
func renderPage(parent context.Context, u *url.URL, source []byte) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	return browserRun(ctx, u, source, "", nil)
}

func browserRun(ctx context.Context, u *url.URL, source []byte, profile string, use func(context.Context) (string, error)) (string, error) {
	opts := append([]chromedp.ExecAllocatorOption{}, chromedp.DefaultExecAllocatorOptions[:]...)
	if use != nil {
		opts = append(opts, chromedp.UserDataDir(profile), chromedp.WindowSize(1400, 1400))
	}
	opts = append(opts, chromedp.ProxyServer("http://127.0.0.1:1"), chromedp.Flag("proxy-bypass-list", "<-loopback>"), chromedp.Flag("no-sandbox", false), chromedp.Flag("disable-quic", true), chromedp.Flag("disable-extensions", true), chromedp.Flag("force-webrtc-ip-handling-policy", "disable_non_proxied_udp"))
	if runtime.GOOS == "windows" {
		for _, dir := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
			file := filepath.Join(os.Getenv(dir), "Microsoft", "Edge", "Application", "msedge.exe")
			if _, e := os.Stat(file); e == nil {
				opts = append(opts, chromedp.ExecPath(file))
				break
			}
		}
	}
	alloc, stop := chromedp.NewExecAllocator(ctx, opts...)
	defer stop()
	tab, closeTab := chromedp.NewContext(alloc)
	defer closeTab()
	var calls atomic.Int32
	frozen, _ := ctx.Value(freezeKey{}).(*atomic.Bool)
	chromedp.ListenTarget(tab, func(event any) {
		ev, ok := event.(*fetch.EventRequestPaused)
		if !ok {
			return
		}
		if frozen != nil && frozen.Load() && ev.Request.Method == "POST" {
			if trap, _ := ctx.Value(trapKey{}).(*postTrap); trap != nil {
				trap.observe(ev)
			}
		}
		go func() {
			exec := cdp.WithExecutor(tab, chromedp.FromContext(tab).Target)
			deny := func() { _ = fetch.FailRequest(ev.RequestID, network.ErrorReasonBlockedByClient).Do(exec) }
			addr, e := url.Parse(ev.Request.URL)
			if e != nil || !safe(addr) || ev.Request.Method != "GET" || calls.Add(1) > 650 || (frozen != nil && frozen.Load()) {
				deny()
				return
			}
			data, typ := source, "text/html; charset=utf-8"
			if use != nil && ev.ResourceType == network.ResourceTypeDocument {
				if domain(addr) != domain(u) {
					deny()
					return
				}
				b, h, s, err := get(tab, addr)
				if err != nil {
					deny()
					return
				}
				headers := []*fetch.HeaderEntry{{Name: "Content-Type", Value: h.Get("Content-Type")}, {Name: "Content-Security-Policy", Value: "form-action 'none'; object-src 'none'"}}
				if s >= 300 && s < 400 {
					next, err := addr.Parse(h.Get("Location"))
					if err != nil || !safe(next) || domain(next) != domain(u) {
						deny()
						return
					}
					headers = append(headers, &fetch.HeaderEntry{Name: "Location", Value: next.String()})
				}
				_ = fetch.FulfillRequest(ev.RequestID, int64(s)).WithResponseHeaders(headers).WithBody(base64.StdEncoding.EncodeToString(b)).Do(exec)
				return
			}
			if ev.ResourceType != network.ResourceTypeDocument || cleanURL(addr) != cleanURL(u) {
				if ev.ResourceType != network.ResourceTypeScript && ev.ResourceType != network.ResourceTypeStylesheet && ev.ResourceType != network.ResourceTypeXHR && ev.ResourceType != network.ResourceTypeFetch {
					deny()
					return
				}
				if domain(addr) != domain(u) && !strings.HasSuffix(addr.Hostname(), "."+domain(u)) && !rx("(^|[.])(jsdelivr.net|hsforms.net|hsforms.com|jquery.com|cdnjs.cloudflare.com|unpkg.com|website-files.com|webflow.com|webflow.io|cloudfront.net)$").MatchString(addr.Hostname()) {
					deny()
					return
				}
				b, h, s, e := get(tab, addr)
				if e != nil || s != 200 {
					deny()
					return
				}
				data, typ = b, h.Get("Content-Type")
			}
			_ = fetch.FulfillRequest(ev.RequestID, 200).WithResponseHeaders([]*fetch.HeaderEntry{{Name: "Content-Type", Value: typ}}).WithBody(base64.StdEncoding.EncodeToString(data)).Do(exec)
		}()
	})
	var html string
	if use != nil {
		if err := chromedp.Run(tab, fetch.Enable(), chromedp.Navigate(cleanURL(u))); err != nil {
			return "", err
		}
		return use(tab)
	}
	err := chromedp.Run(tab, fetch.Enable(), chromedp.Navigate(cleanURL(u)), chromedp.Sleep(1800*time.Millisecond), chromedp.OuterHTML("html", &html, chromedp.ByQuery))
	return html, err
}
