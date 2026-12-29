package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const endpoint = "https://releases.luohuagen.xyz/api/site-worker/"

type job struct {
	ID, Site, Lease, Mode, Fingerprint, Seal string
	Values                                   []string
}
type client struct {
	key    string
	server string
}

var transport = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var denied = errors.New("device credential rejected")

func (c client) call(ctx context.Context, path string, data any, out any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.server+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Worker-Forms", "1")
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, e := transport.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 409 {
		return denied
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("CRM HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(out)
}
func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}
func (c client) handle(ctx context.Context, j job) {
	if j.Mode != "" {
		c.runForm(ctx, j)
		return
	}
	defer func() {
		if recover() != nil {
			log.Print("scan stopped, lease will expire ", j.ID)
		}
	}()
	task, cancel := context.WithTimeout(ctx, 600*time.Second)
	defer cancel()
	go func() {
		for wait(task, 30*time.Second) {
			if e := c.call(task, j.ID+"/heartbeat", map[string]string{"lease": j.Lease}, &struct{}{}); e == denied {
				cancel()
				return
			}
		}
	}()
	r := intelligent(task, j.Site)
	cancel()
	r.Lease = j.Lease
	for i := 0; i < 3 && ctx.Err() == nil; i++ {
		e := c.call(ctx, j.ID+"/result", r, &struct{}{})
		if e == nil {
			log.Print(j.ID, " ", r.State)
			return
		}
		if e == denied {
			return
		}
		log.Print("report ", e)
		wait(ctx, 5*time.Second)
	}
}
func run(ctx context.Context) {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	if runtimeLog := os.Getenv("ProgramData"); runtimeLog != "" {
		logfile := filepath.Join(runtimeLog, "OrderPinISO", "logs", "worker.log")
		if f, e := os.OpenFile(logfile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600); e == nil {
			defer f.Close()
			log.SetOutput(f)
		}
	}
	data, e := os.ReadFile(filepath.Join(dir, "worker.key"))
	if e != nil {
		log.Print(e)
		return
	}
	c := client{strings.TrimSpace(string(data)), endpoint}
	log.Print("Browser Use Worker started")
	if _, e := os.Stat(filepath.Join(dir, "openai.key")); e != nil {
		log.Print("missing openai.key")
		return
	}
	var jobs sync.WaitGroup
	defer jobs.Wait()
	for ctx.Err() == nil {
		// Acknowledge an upgrade only between claims, after all result uploads finish.
		marker := filepath.Join(dir, "update.request")
		if st, err := os.Stat(marker); err == nil && time.Since(st.ModTime()) < 15*time.Minute {
			jobs.Wait()
			if nonce, err := os.ReadFile(marker); err == nil && len(nonce) == 32 {
				ack := filepath.Join(os.Getenv("ProgramData"), "OrderPinISO", "logs", "update.ready")
				_ = os.WriteFile(ack, nonce, 0600)
				wait(ctx, 2*time.Second)
				continue
			}
		}
		var j job
		err := c.call(ctx, "claim", struct{}{}, &j)
		if err != nil {
			log.Print("claim ", err)
			wait(ctx, time.Minute)
			continue
		}
		if j.ID == "" {
			wait(ctx, 10*time.Second)
			continue
		}
		jobs.Add(1)
		go func() { defer jobs.Done(); c.handle(ctx, j) }()
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "evidence" {
		captureOnly()
		return
	}
	if len(os.Args) == 3 && (os.Args[1] == "ai" || os.Args[1] == "browser-test") {
		ctx, cancel := context.WithTimeout(context.Background(), 450*time.Second)
		defer cancel()
		r, e := aiScan(ctx, os.Args[2], os.Args[1] == "browser-test")
		if e != nil {
			log.Fatal(e)
		}
		json.NewEncoder(os.Stdout).Encode(r)
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "pilot" {
		var token string
		if _, e := fmt.Fscan(os.Stdin, &token); e != nil || !strings.HasPrefix(token, "opw_") {
			log.Fatal("worker credential required")
		}
		c := client{token, endpoint}
		ctx, stop := context.WithTimeout(context.Background(), 15*time.Minute)
		defer stop()
		var group sync.WaitGroup
		for i := 0; i < 2; i++ {
			group.Add(1)
			go func() {
				defer group.Done()
				for ctx.Err() == nil {
					var task job
					if err := c.call(ctx, "claim", struct{}{}, &task); err != nil {
						log.Print(err)
						return
					}
					if task.ID == "" {
						return
					}
					c.handle(ctx, task)
				}
			}()
		}
		group.Wait()
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "inspect" {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		json.NewEncoder(os.Stdout).Encode(discover(ctx, os.Args[2]))
		return
	}
	service()
}
