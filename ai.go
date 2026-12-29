package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

func intelligent(ctx context.Context, site string) result {
	a, stop := context.WithTimeout(ctx, 420*time.Second)
	r, err := aiScan(a, site, false)
	stop()
	if err == nil && (r.State == "found" || r.State == "review") {
		return r
	}
	if err != nil {
		log.Printf("AI unavailable: %v", err)
	}
	f, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	alt := discover(f, site)
	alt.Trace = r.Trace
	if err == nil && alt.URL == "" {
		r.Note = short(r.Note+" · "+alt.Note, 490)
		return r
	}
	if alt.State == "found" {
		alt.State = "review"
	}
	intro := "AI 未确认 · 规则补查 · "
	if err != nil {
		code := "浏览器启动或首页访问失败"
		if a.Err() == context.DeadlineExceeded {
			code = "任务超时"
		}
		if strings.HasPrefix(err.Error(), "stage:") {
			code = strings.TrimPrefix(err.Error(), "stage:")
		}
		intro = "AI 异常（" + code + "） · 规则补查 · "
	}
	alt.Note = short(intro+alt.Note, 490)
	return alt
}

func aiScan(ctx context.Context, site string, probe bool) (result, error) {
	var r result
	u, e := url.Parse(site)
	if e != nil || !safe(u) {
		return r, fmt.Errorf("invalid site")
	}
	profile, e := os.MkdirTemp("", "op-edge-")
	if e != nil {
		return r, e
	}
	defer os.RemoveAll(profile)
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	py := filepath.Join(dir, "venv", "Scripts", "python.exe")
	if runtime.GOOS != "windows" {
		py = os.Getenv("OP_PYTHON")
	}
	_, e = browserRun(ctx, u, nil, profile, func(tab context.Context) (string, error) {
		raw, err := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
		if err != nil {
			return "", err
		}
		parts := strings.Fields(string(raw))
		if len(parts) < 2 {
			return "", fmt.Errorf("missing browser endpoint")
		}
		ws := "ws://127.0.0.1:" + parts[0] + parts[1]
		out := filepath.Join(profile, "op-report.json")
		args := []string{"-I", "-B", filepath.Join(dir, "agent.py"), ws, site, out, string(chromedp.FromContext(tab).Target.TargetID)}
		if probe {
			args = append(args, "--probe")
		}
		cmd := exec.CommandContext(tab, py, args...)
		cmd.Dir = os.TempDir()
		if runtime.GOOS != "windows" {
			cmd.Stderr = os.Stderr
		}
		if err := cmd.Run(); err != nil {
			if tab.Err() != nil {
				return "", fmt.Errorf("stage:任务超时或取消")
			}
			var failure struct {
				Stage string
				Error string
			}
			if b, readErr := os.ReadFile(out); readErr == nil && json.Unmarshal(b, &failure) == nil && rx("^[a-z_]{1,30}$").MatchString(failure.Stage) && rx("^[a-z_]{1,60}$").MatchString(failure.Error) {
				return "", fmt.Errorf("stage:%s/%s", failure.Stage, failure.Error)
			}
			return "", fmt.Errorf("stage:Python 启动或运行失败")
		}
		b, err := os.ReadFile(out)
		if err != nil {
			return "", err
		}
		return "", json.Unmarshal(b, &r)
	})
	if e == nil && r.URL != "" {
		dest, err := url.Parse(r.URL)
		if err != nil || !safe(dest) || domain(dest) != domain(u) {
			return result{}, fmt.Errorf("invalid result URL")
		}
		r.URL = cleanURL(dest)
	}
	if e == nil && (r.State == "found" || r.State == "review") && r.URL == "" {
		return result{}, fmt.Errorf("missing page")
	}
	return r, e
}
