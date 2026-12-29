package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/chromedp/cdproto/page"
	rt "github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
)

//go:embed form.js
var formScript string

type freezeKey struct{}
type snapshot struct {
	Clip   *page.Viewport  `json:"clip"`
	URL    string          `json:"url"`
	Title  string          `json:"title"`
	Meta   json.RawMessage `json:"meta"`
	Extra  json.RawMessage `json:"extra"`
	Issues []string        `json:"issues"`
	Pairs  [][2]string     `json:"-"`
}
type evidence struct {
	Lease       string            `json:"lease"`
	URL         string            `json:"url,omitempty"`
	Title       string            `json:"title,omitempty"`
	Meta        json.RawMessage   `json:"meta,omitempty"`
	Extra       json.RawMessage   `json:"extra,omitempty"`
	Fingerprint string            `json:"fingerprint,omitempty"`
	Before      string            `json:"before,omitempty"`
	After       string            `json:"after,omitempty"`
	Issues      []string          `json:"issues,omitempty"`
	Error       string            `json:"error,omitempty"`
	Code        int               `json:"code,omitempty"`
	Signals     map[string]string `json:"signals,omitempty"`
	Destination string            `json:"destination,omitempty"`
	Seal        string            `json:"seal,omitempty"`
	Encoding    string            `json:"encoding,omitempty"`
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func readForm(tab context.Context, payload string) (snapshot, error) {
	var out snapshot
	err := chromedp.Run(tab, chromedp.ActionFunc(func(ctx context.Context) error {
		tree, e := page.GetFrameTree().Do(ctx)
		if e != nil {
			return e
		}
		world, e := page.CreateIsolatedWorld(tree.Frame.ID).WithWorldName("op-forms").Do(ctx)
		if e != nil {
			return e
		}
		obj, ex, e := rt.Evaluate(formScript + "(" + payload + ")").WithContextID(world).WithReturnByValue(true).Do(ctx)
		if e != nil {
			return e
		}
		if ex != nil {
			return errors.New("field extraction failed")
		}
		var pairs struct {
			Pairs [][2]string `json:"pairs"`
		}
		if err := json.Unmarshal(obj.Value, &pairs); err != nil {
			return err
		}
		out.Pairs = pairs.Pairs
		return json.Unmarshal(obj.Value, &out)
	}))
	return out, err
}
func photo(tab context.Context, issues *[]string) string {
	var data []byte
	// Capture the actual fields, including those outside the current viewport.
	_ = chromedp.Run(tab, chromedp.Sleep(600*time.Millisecond))
	bounds, _ := readForm(tab, `{"bounds":true}`)
	if issues != nil {
		*issues = append(*issues, bounds.Issues...)
		if bounds.Clip == nil {
			*issues = append(*issues, "无法定位完整表单")
		}
	}
	_ = chromedp.Run(tab, chromedp.ActionFunc(func(ctx context.Context) error {
		shot := page.CaptureScreenshot().WithFormat(page.CaptureScreenshotFormatJpeg).WithQuality(72)
		if bounds.Clip != nil {
			shot = shot.WithCaptureBeyondViewport(true).WithClip(bounds.Clip)
		}
		b, e := shot.Do(ctx)
		if len(b) > 300000 {
			b, e = shot.WithQuality(42).Do(ctx)
		}
		if e == nil {
			data = b
		}
		return e
	}))
	if len(data) > 300000 || len(data) < 4 || data[0] != 255 {
		return ""
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	first := img.At(0, 0)
	area := img.Bounds()
	for y := 0; y < area.Dy(); y += 2 {
		for x := 0; x < area.Dx(); x += 2 {
			if img.At(x, y) != first {
				return base64.StdEncoding.EncodeToString(data)
			}
		}
	}
	return ""
}
func receipt(code int, contentType string, b []byte) map[string]string {
	sig := map[string]string{"body_sha256": digest(b)}
	if strings.Contains(contentType, "json") {
		var v map[string]any
		if json.Unmarshal(b, &v) != nil {
			return sig
		}
		if v["success"] == true {
			sig["success"] = "true"
		}
		if v["success"] == false || v["error"] != nil || v["errors"] != nil {
			sig["error"] = "true"
		}
		for _, k := range []string{"submission_id", "ticket_id", "confirmation_id", "reference_id"} {
			if id, ok := v[k]; ok && rx("^[a-z0-9_-]{3,64}$").MatchString(fmt.Sprint(id)) && id != nil && !rx("^(true|false|none|null|undefined|error|success|unknown|0+)$").MatchString(fmt.Sprint(id)) {
				sig["receipt"] = fmt.Sprint(id)
				break
			}
		}
	} else if strings.Contains(contentType, "html") {
		doc, e := goquery.NewDocumentFromReader(bytes.NewReader(b))
		if e != nil {
			return sig
		}
		doc.Find("script,style,template,noscript,[hidden],[aria-hidden=true]").Remove()
		if doc.Find("form").Length() > 0 {
			sig["has_form"] = "true"
		}
		heading := normalize(doc.Find("title,h1,h2").Text())
		text := normalize(doc.Find("body").Text())
		if s := rx("thank you|message sent|submission received").FindString(heading); s != "" {
			sig["heading"] = s
		}
		if s := rx("(your )?(message|request|inquiry|submission|form) (has been |was )?(successfully )?(sent|received|submitted)").FindString(text); s != "" {
			sig["confirmation"] = s
		}
		if rx("failed|invalid|error|try again|captcha|required field|not sent").MatchString(text) {
			sig["error"] = "true"
		}
	}
	return sig
}
func prepareStandard(site, action string, pairs [][2]string) (draft, error) {
	dest, err := url.Parse(action)
	origin, _ := url.Parse(site)
	if err != nil || !safe(dest) || dest.Scheme != "https" || dest.Host != origin.Host || origin.Scheme != "https" || action != cleanURL(dest) || len(pairs) == 0 {
		return draft{}, errors.New("不符合标准同源提交条件")
	}
	values := url.Values{}
	for _, p := range pairs {
		if p[0] == "" || values.Has(p[0]) {
			return draft{}, errors.New("字段重复")
		}
		values.Set(p[0], p[1])
	}
	return draft{action, "application/x-www-form-urlencoded", values.Encode()}, nil
}
func sendOnce(ctx context.Context, site string, payload draft, permit func() error, e *evidence) error {
	action, body := payload.URL, payload.Body
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, action, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", payload.Type)
	origin, _ := url.Parse(site)
	req.Header.Set("Origin", "https://"+origin.Host)
	req.Header.Set("Referer", site)
	req.Header.Set("User-Agent", "OrderPin/1.0 (business inquiry)")
	if permit() != nil {
		return errors.New("未取得一次性许可，不发送")
	}
	resp, err := web.Do(req)
	if err != nil {
		return errors.New("请求结果未知，禁止重发")
	}
	defer resp.Body.Close()
	e.Code = resp.StatusCode
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1000001))
	if err != nil || len(b) > 1000000 {
		return errors.New("回执不完整")
	}
	e.Signals = receipt(e.Code, resp.Header.Get("Content-Type"), b)
	e.Signals["request_sha256"] = digest([]byte(body))
	return nil
}
func collect(ctx context.Context, j job, permit func() error) evidence {
	ev := evidence{Lease: j.Lease}
	u, err := url.Parse(j.Site)
	if err != nil || !safe(u) {
		ev.Error = "无效地址"
		return ev
	}
	dir, err := os.MkdirTemp("", "op-evidence-")
	if err != nil {
		ev.Error = "浏览器目录不可用"
		return ev
	}
	defer os.RemoveAll(dir)
	var freeze atomic.Bool
	trap := &postTrap{}
	ctx = context.WithValue(ctx, trapKey{}, trap)
	ctx = context.WithValue(ctx, freezeKey{}, &freeze)
	_, err = browserRun(ctx, u, nil, dir, func(tab context.Context) (string, error) {
		if err := chromedp.Run(tab, chromedp.Sleep(2300*time.Millisecond)); err != nil {
			return "", err
		}
		s, err := readForm(tab, "null")
		if err != nil {
			return "", err
		}
		if v, err := url.Parse(s.URL); err != nil || !safe(v) || domain(v) != domain(u) {
			return "", errors.New("目标域名不匹配")
		}
		ev.URL = s.URL
		ev.Title = s.Title
		ev.Meta = s.Meta
		ev.Extra = s.Extra
		ev.Before = photo(tab, nil)
		if string(s.Meta) == "null" || len(s.Meta) == 0 {
			ev.Issues = []string{"未检测到标准表单"}
			return "", nil
		}
		ev.Fingerprint = digest(append([]byte(s.URL), s.Meta...))
		if j.Fingerprint != "" && j.Fingerprint != ev.Fingerprint {
			old := rx(`,"dynamic":(true|false)`).ReplaceAll(s.Meta, nil)
			if digest(append([]byte(s.URL), old...)) == j.Fingerprint {
				ev.Fingerprint = j.Fingerprint
			}
		}
		if j.Mode == "capture" {
			return "", nil
		}
		if ev.Before == "" || j.Fingerprint != ev.Fingerprint || j.Site != s.URL {
			ev.Issues = []string{"页面或表单变化，需重新采集"}
			return "", nil
		}
		var m struct {
			Reason, Action string
			Dynamic        bool
			Fields         []json.RawMessage
		}
		if json.Unmarshal(s.Meta, &m) != nil || len(j.Values) != len(m.Fields) {
			return "", errors.New("表单内容不一致")
		}
		freeze.Store(true)
		data, _ := json.Marshal(map[string]any{"meta": s.Meta, "values": j.Values})
		filled, err := readForm(tab, string(data))
		if err != nil {
			return "", err
		}
		ev.Issues = filled.Issues
		ev.After = photo(tab, &ev.Issues)
		if m.Reason != "" {
			ev.Issues = append(ev.Issues, m.Reason)
		}
		if ev.After == "" {
			ev.Issues = append(ev.Issues, "缺少填写截图")
		}
		if len(ev.Issues) > 0 {
			return "", nil
		}
		var payload draft
		if m.Dynamic {
			trap.arm()
			_, err = readForm(tab, `{"simulate":true}`)
			if err == nil {
				chromedp.Run(tab, chromedp.Sleep(1600*time.Millisecond))
				payload, err = trap.valid(j.Site, filled.Pairs)
			}
		} else {
			payload, err = prepareStandard(j.Site, m.Action, filled.Pairs)
		}
		if err != nil {
			ev.Issues = append(ev.Issues, "未获得唯一且可核对的安全提交请求，请人工处理")
			return "", nil
		}
		ev.Destination = payload.URL
		ev.Encoding = payload.Type
		ev.Seal = digest([]byte(payload.URL + "\n" + payload.Type + "\n" + payload.Body))
		if j.Mode == "send" {
			if j.Seal != ev.Seal {
				ev.Issues = append(ev.Issues, "请求内容或目标已变化，禁止发送")
				return "", nil
			}
			if err := sendOnce(ctx, j.Site, payload, permit, &ev); err != nil {
				ev.Error = err.Error()
			}
		}
		return "", nil
	})
	if err != nil {
		ev.Error = "浏览器加载或字段读取失败"
	}
	return ev
}
func (c client) runForm(ctx context.Context, j job) {
	task, stop := context.WithTimeout(ctx, 115*time.Second)
	defer stop()
	prefix := "forms/" + j.ID + "/"
	e := collect(task, j, func() error {
		return c.call(task, prefix+"permit", map[string]string{"lease": j.Lease, "fingerprint": j.Fingerprint, "seal": j.Seal}, &struct{}{})
	})
	for i := 0; i < 3; i++ {
		err := c.call(ctx, prefix+"result", e, &struct{}{})
		if err == nil || err == denied {
			return
		}
		log.Print("evidence upload ", err)
		wait(ctx, 3*time.Second)
	}
}
func captureOnly() {
	var token string
	if _, err := fmt.Fscan(os.Stdin, &token); err != nil || !strings.HasPrefix(token, "opw_") {
		log.Fatal("missing key")
	}
	c := client{token, endpoint}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				var j job
				if err := c.call(context.Background(), "forms/capture", struct{}{}, &j); err != nil || j.ID == "" || j.Mode != "capture" {
					return
				}
				c.runForm(context.Background(), j)
				log.Print("captured ", j.ID)
			}
		}()
	}
	wg.Wait()
}
