package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

type result struct {
	Trace  []string `json:"trace,omitempty"`
	State  string   `json:"state"`
	URL    string   `json:"url,omitempty"`
	Kind   string   `json:"kind,omitempty"`
	Fields []string `json:"fields,omitempty"`
	Note   string   `json:"note"`
	Lease  string   `json:"lease,omitempty"`
}

func public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.Is4() || !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, v := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "168.63.129.16/32"} {
		if netip.MustParsePrefix(v).Contains(a) {
			return false
		}
	}
	return true
}

var web = &http.Client{Timeout: 16 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport: &http.Transport{MaxIdleConns: 16, IdleConnTimeout: 30 * time.Second, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		h, p, e := net.SplitHostPort(addr)
		if e != nil || (p != "443" && p != "80") {
			return nil, errors.New("invalid address")
		}
		ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip4", h)
		if e != nil {
			return nil, e
		}
		for _, ip := range ips {
			if !public(ip) {
				return nil, errors.New("nonpublic destination")
			}
		}
		for _, ip := range ips {
			d := net.Dialer{Timeout: 5 * time.Second}
			conn, e := d.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), p))
			if e == nil {
				return conn, nil
			}
		}
		return nil, errors.New("unreachable")
	}}}

func domain(u *url.URL) string { return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") }
func safe(u *url.URL) bool {
	return u != nil && u.User == nil && u.Port() == "" && (u.Scheme == "https" || u.Scheme == "http") && strings.Contains(u.Hostname(), ".") && len(u.String()) <= 1024
}
func cleanURL(u *url.URL) string {
	v := *u
	v.RawQuery = ""
	v.Fragment = ""
	v.ForceQuery = false
	if v.Path == "" {
		v.Path = "/"
	}
	return v.String()
}
func get(ctx context.Context, u *url.URL) ([]byte, http.Header, int, error) {
	if !safe(u) {
		return nil, nil, 0, errors.New("invalid URL")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if e != nil {
		return nil, nil, 0, e
	}
	req.Header.Set("User-Agent", "OrderPin/1.0 (public business contact discovery)")
	resp, e := web.Do(req)
	if e != nil {
		return nil, nil, 0, e
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, 3000000))
	return b, resp.Header, resp.StatusCode, e
}
func rx(s string) *regexp.Regexp { return regexp.MustCompile("(?i)" + s) }

var partner = rx("partner|strategic alliance|joint venture|business development|reseller|渠道合作")
var contact = rx("contact|inquir|reach us|get in touch|talk to|connect with|send (us )?a message")
var sales = rx("get started|quote|demo|pricing|sales|merchant application|monthly volume|processing volume|monthly processing")
var skip = rx("privacy|careers|job-|blog/|login|sign-in|support|complaint|unsubscribe|/terms|/news/|password|checkout|submit-ticket")
var reject = rx("newsletter|subscribe|job application|support ticket|customer support only|submit a resume|sign in to|do not solicit|no solicitations")
var challenge = rx("just a moment|are you a robot|access denied|verify you are human|attention required|forbidden|buy this domain|domain (is )?for sale")
var email = rx("e[-_ ]?mail")
var box = rx("message|comment|textarea|inquiry|details|how can we help")
var embed = rx("hsforms|hubspot.*forms|jotform|typeform|formstack|docs.google.com/forms|forms.office|formidable|data-form-id|wufoo[.]com/(embed|forms)|leadconnectorhq[.]com/widget/form|formsite[.]com|cognitoforms[.]com|forms[.]zohopublic")
var mailbox = rx("^[a-z0-9._%+-]+@[a-z0-9.-]+[.][a-z]{2,}$")
var schedule = rx("calendly[.]com/|meetings[.]hubspot[.]com/|acuityscheduling[.]com/")
var contactPurpose = rx("partner(ship)?s? *:|strategic alliances? *:|business development *:")

func channels(doc *goquery.Document, u *url.URL, out map[string]int) {
	doc.Find("a[href],iframe[src]").Each(func(_ int, a *goquery.Selection) {
		h := strings.TrimSpace(a.AttrOr("href", a.AttrOr("src", "")))
		if schedule.MatchString(h) && rank(u.Path) > 0 {
			out["预约页 "+short(cleanURL(u), 90)] = 3
		}
		if !strings.HasPrefix(strings.ToLower(h), "mailto:") {
			return
		}
		addr := strings.ToLower(strings.TrimSpace(strings.Split(h[7:], "?")[0]))
		if !mailbox.MatchString(addr) || len(addr) > 80 || rx("^(privacy|abuse|noreply|no-reply|support|careers|billing|compliance)@").MatchString(addr) {
			return
		}
		k := "公开邮箱 " + addr
		label := ""
		if prev := a.Get(0).PrevSibling; prev != nil {
			label = normalize(prev.Data)
		}
		if contactPurpose.MatchString(label) || partner.MatchString(strings.Split(addr, "@")[0]) {
			delete(out, k)
			out["合作邮箱 "+addr] = 5
		} else if out["合作邮箱 "+addr] == 0 {
			out[k] = 1
		}
	})
}

func normalize(s string) string { return strings.Join(strings.Fields(s), " ") }
func rank(s string) int {
	s = strings.NewReplacer("-", " ", "_", " ").Replace(s)
	switch {
	case partner.MatchString(s):
		return 3
	case contact.MatchString(s):
		return 2
	case sales.MatchString(s):
		return 1
	}
	return 0
}
func short(s string, n int) string {
	r := []rune(normalize(s))
	if len(r) > n {
		return string(r[:n])
	}
	return string(r)
}
func classify(doc *goquery.Document, u *url.URL) (result, int) {
	page := u.Path + " " + doc.Find("title,h1").First().Text()
	best := result{}
	score := 0
	doc.Find("form").Each(func(_ int, f *goquery.Selection) {
		f.Find("script,style").Remove()
		text := normalize(f.Text() + " " + f.AttrOr("id", "") + " " + f.AttrOr("class", ""))
		if reject.MatchString(text) {
			return
		}
		var fields []string
		var hints string
		f.Find("input,select,textarea").Each(func(_ int, x *goquery.Selection) {
			typ := strings.ToLower(x.AttrOr("type", goquery.NodeName(x)))
			if typ == "hidden" || typ == "submit" || typ == "button" || typ == "reset" || x.Is("[disabled]") {
				return
			}
			name := x.AttrOr("name", "")
			if rx("honeypot|_hp_|recaptcha|g-recaptcha|turnstile|^website_confirm|^_wp").MatchString(name) {
				return
			}
			label := x.AttrOr("placeholder", x.AttrOr("aria-label", name))
			if id := x.AttrOr("id", ""); id != "" {
				f.Find("label").Each(func(_ int, l *goquery.Selection) {
					if l.AttrOr("for", "") == id {
						label = l.Text()
					}
				})
			}
			if x.Is("[required],[aria-required=true]") && !strings.Contains(label, "*") {
				label += " *"
			}
			hints += " " + typ + " " + name + " " + label
			if len(fields) < 40 {
				fields = append(fields, short(typ+" "+label, 90))
			}
		})
		if !email.MatchString(hints+" "+text) || len(fields) < 2 || strings.Contains(hints, "password") {
			return
		}
		option := ""
		f.Find("option").Each(func(_ int, o *goquery.Selection) {
			if partner.MatchString(o.Text()) && option == "" {
				option = short(o.Text(), 80)
			}
		})
		r := result{URL: cleanURL(u), Fields: fields, Kind: "contact", State: "found", Note: "公开留言表单，需确认接收合作咨询"}
		s := 5
		switch {
		case option != "":
			r.Kind = "partner"
			s = 10
			r.Note = "合作选项 " + option
		case partner.MatchString(strings.ReplaceAll(page, "-", " ")):
			r.Kind = "partner"
			r.State = "review"
			s = 6
			r.Note = "页面提及合作，需核对表单用途"
		case sales.MatchString(hints+" "+text+" "+strings.ReplaceAll(u.Path, "-", " ")) || f.Find("[name=volume][required]").Length() > 0:
			r.Kind = "sales"
			r.State = "review"
			s = 2
			r.Note = "可能用于开户、询价或预约"
		}
		if !box.MatchString(hints) {
			r.State = "review"
			r.Note += " · 未识别留言栏"
			s--
		}
		if f.Find("[class*=captcha],[class*=turnstile],input[type=checkbox][required]").Length() > 0 {
			r.State = "review"
			r.Note += " · 有验证或同意项"
			s--
		}
		if s < 1 {
			s = 1
		}
		if s > score {
			best = r
			score = s
		}
	})
	if score == 0 && doc.Find("[id*='hubspot'][id*='form'],.hbspt-form,.sqs-form-block-context,.sqs-block-form,.hs-form-frame,.wix-forms,.wixui-form,.wpforms-container,.gform_wrapper,.wpcf7-form,.elementor-form,[data-form-id]").Length() > 0 && rank(u.Path+" "+page) > 0 {
		if !reject.MatchString(normalize(doc.Find("form").Text())) {
			return result{URL: cleanURL(u), State: "review", Kind: "unknown", Note: "联系或合作页含表单组件，需复核用途"}, 3
		}
	}
	if doc.Find("[id*='wufoo'],[class*='wufoo'],iframe[src*='wufoo.com/embed']").Length() > 0 && rank(u.Path) > 0 {
		return result{URL: cleanURL(u), State: "review", Kind: "contact", Note: "Wufoo 嵌入表单，需复核用途"}, 3
	}
	if score == 0 && doc.Find("iframe,script[src],[data-form-id]").FilterFunction(func(_ int, s *goquery.Selection) bool {
		src := s.AttrOr("src", "")
		return embed.MatchString(src) || rx("infusionsoft[.](com|app)/app/form/").MatchString(src) || s.Is("[data-form-id]")
	}).Length() > 0 {
		return result{URL: cleanURL(u), State: "review", Kind: "unknown", Note: "发现嵌入式表单，需人工核验"}, 1
	}
	return best, score
}

func discover(ctx context.Context, site string) result {
	start, err := url.Parse(site)
	if err != nil || !safe(start) {
		return result{State: "blocked", Note: "网址无效"}
	}
	queue := map[string]int{cleanURL(start): 10}
	seen := map[string]bool{}
	alternatives := map[string]int{}
	add := func(base *url.URL, link, label string) {
		u, e := base.Parse(link)
		booking := rx("^(book now|book a call|schedule a call)$").MatchString(normalize(label))
		if e != nil || !safe(u) || domain(u) != domain(start) || (skip.MatchString(u.Path+" "+label) && !(booking && strings.Contains(u.Path, "professional-support"))) {
			return
		}
		dest := cleanURL(u)
		if booking {
			label = "contact"
		}
		if rx("integrated software|software vendor|integration partnership").MatchString(label) {
			label = "partner"
		}
		if r := rank(u.Path + " " + label); r > queue[dest] && !seen[dest] {
			queue[dest] = r
		}
	}
	best := result{State: "empty", Note: "未识别到适用的公开表单"}
	high, visited, dynamic := 0, 0, 0
	for len(queue) > 0 && visited < 8 && ctx.Err() == nil {
		var keys []string
		for k := range queue {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			a, b := keys[i], keys[j]
			if queue[a] != queue[b] {
				return queue[a] > queue[b]
			}
			return a < b
		})
		k := keys[0]
		priority := queue[k]
		delete(queue, k)
		if seen[k] {
			continue
		}
		if high >= 8 || (high == 5 && priority < 3) || (high == 6 && priority < 2) {
			break
		}
		u, _ := url.Parse(k)
		var b []byte
		status := 0
		for n := 0; n < 5; n++ {
			seen[cleanURL(u)] = true
			var headers http.Header
			b, headers, status, err = get(ctx, u)
			if err != nil || status < 300 || status >= 400 {
				break
			}
			next, e := u.Parse(headers.Get("Location"))
			if e != nil || !safe(next) || domain(next) != domain(start) {
				if high == 0 {
					best = result{State: "blocked", Note: "跳转其他域名或不安全地址"}
				}
				break
			}
			u = next
		}
		visited++
		if status == 401 || status == 403 || status == 429 || status == 451 {
			if high == 0 {
				best = result{State: "blocked", Note: fmt.Sprintf("HTTP %d，需人工核验", status)}
			}
			break
		}
		if err != nil || status != 200 {
			if visited == 1 && best.State != "blocked" {
				best = result{State: "failed", Note: fmt.Sprintf("首页连接异常或 HTTP %d", status)}
			}
			if visited == 1 {
				break
			}
			continue
		}
		doc, e := goquery.NewDocumentFromReader(bytes.NewReader(b))
		if e != nil {
			continue
		}
		if challenge.MatchString(doc.Find("title").Text()) {
			if high == 0 {
				best = result{State: "blocked", Note: "页面验证、拒绝访问或域名停放"}
			}
			break
		}
		scan := func(doc *goquery.Document) {
			channels(doc, u, alternatives)
			doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) { add(u, a.AttrOr("href", ""), short(a.Text(), 100)) })
			v, s := classify(doc, u)
			if s > high {
				best = v
				high = s
			}
		}
		scan(doc)
		if visited == 1 && len(queue) == 0 && high == 0 {
			sm, _ := u.Parse("/sitemap.xml")
			data, _, code, _ := get(ctx, sm)
			var links struct {
				Loc []string `xml:"url>loc"`
			}
			if code == 200 && xml.Unmarshal(data, &links) == nil {
				for _, l := range links.Loc {
					add(u, l, "")
				}
			}
		}
		if dynamic < 3 && high < 5 && doc.Find("script").Length() > 0 && (priority < 10 || len(queue) == 0 || high == 1) {
			dynamic++
			if html, e := renderPage(ctx, u, b); e == nil {
				if d, e := goquery.NewDocumentFromReader(strings.NewReader(html)); e == nil {
					scan(d)
				}
			} else if high == 0 {
				best = result{State: "failed", Note: "动态页面加载失败，检查 Edge 或网络"}
			}
		}
	}
	if ctx.Err() != nil && high == 0 {
		best = result{State: "failed", Note: "任务超时"}
	}
	best.Note += fmt.Sprintf(" · 检查 %d 页", visited)
	var names []string
	for k := range alternatives {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		if alternatives[names[i]] != alternatives[names[j]] {
			return alternatives[names[i]] > alternatives[names[j]]
		}
		return names[i] < names[j]
	})
	for i, k := range names {
		if i >= 3 || len([]rune(best.Note+k)) > 490 {
			break
		}
		best.Note += " · " + k
	}
	return best
}
