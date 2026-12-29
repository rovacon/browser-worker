package main

import (
	"context"
	"golang.org/x/sys/windows/svc"
	"log"
)

type workerService struct{}

func (workerService) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); run(ctx) }()
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	status <- running
	for {
		select {
		case <-done:
			return false, 1
		case r := <-requests:
			switch r.Cmd {
			case svc.Interrogate:
				status <- running
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				cancel()
				<-done
				return false, 0
			}
		}
	}
}
func service() {
	if ok, _ := svc.IsWindowsService(); ok {
		if e := svc.Run("OrderPinISO", workerService{}); e != nil {
			log.Fatal(e)
		}
		return
	}
	run(context.Background())
}
