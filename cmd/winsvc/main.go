// +build windows

// Package winsvc provides Windows service support for SD-HAN.
package main

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows/svc"
)

// ServiceName is the Windows service name.
const ServiceName = "sd-han-daemon"

// windowsService implements the svc.Handler interface.
type windowsService struct{}

func (m *windowsService) Execute(args []string, changes <-chan svc.ChangeRequest, status chan<- svc.Status) (svcSpecificEC bool, exitCode uint32) {
	status <- svc.Status{
		State:     svc.Running,
		Accepts:   svc.AcceptStop | svc.AcceptShutdown,
		Checkpoint: 1,
	}

	for {
		select {
		case c := <-changes:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{
					State:     svc.StopPending,
					Accepts:   0,
					Checkpoint: 2,
				}
				return false, 0
			}
		default:
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// RunService runs the Windows service.
func RunService(name string) {
	isIntSession, err := svc.IsAnInteractiveSession()
	if err != nil {
		fmt.Printf("Failed to determine if service is running in interactive session: %v\n", err)
		os.Exit(1)
	}

	if !isIntSession {
		err := svc.Run(name, &windowsService{})
		if err != nil {
			fmt.Printf("Service failed: %v\n", err)
			os.Exit(1)
		}
	}
}
