package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

type Job struct {
	id     int
	cmd    string
	status string
}

var backgroundJobs = make(map[int]Job)
var jobCounter = 0

func main() {
	reader := bufio.NewReader(os.Stdin)

	for {
		reapBackgroundJobs()

		fmt.Print("$ ")
		input, err := reader.ReadString('\n')
		if err != nil {
			os.Exit(0)
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		if input == "jobs" {
			for i := 1; i <= jobCounter; i++ {
				var targetPid int
				var targetJob Job
				found := false

				for pid, job := range backgroundJobs {
					if job.id == i {
						targetPid = pid
						targetJob = job
						found = true
						break
					}
				}

				if found {
					if targetJob.status == "Done" {
						cleanCmd := strings.TrimSpace(strings.TrimSuffix(targetJob.cmd, "&"))
						fmt.Printf("[%d]-  Done                 %s\n", targetJob.id, cleanCmd)
						delete(backgroundJobs, targetPid)
					} else {
						fmt.Printf("[%d]   Running                 %s\n", targetJob.id, targetJob.cmd)
					}
				}
			}
			continue
		}

		isBackground := false
		originalInput := input
		if strings.HasSuffix(input, "&") {
			isBackground = true
			input = strings.TrimSpace(strings.TrimSuffix(input, "&"))
		}

		if input == "exit 0" {
			os.Exit(0)
		}

		args := strings.Fields(input)
		if len(args) > 0 {
			executeCommand(args[0], args[1:], isBackground, originalInput)
		}
	}
}

func reapBackgroundJobs() {
	for {
		var waitStatus syscall.WaitStatus
		pid, err := syscall.Wait4(-1, &waitStatus, syscall.WNOHANG, nil)

		if pid <= 0 || err != nil {
			break
		}

		if job, exists := backgroundJobs[pid]; exists {
			job.status = "Done"
			backgroundJobs[pid] = job
		}
	}
}

func executeCommand(command string, args []string, isBackground bool, originalInput string) {
	cmd := exec.Command(command, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if isBackground {
		err := cmd.Start()
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: command not found\n", command)
			return
		}
		
		jobCounter++
		pid := cmd.Process.Pid
		backgroundJobs[pid] = Job{id: jobCounter, cmd: originalInput, status: "Running"}

		fmt.Printf("[%d] %d\n", jobCounter, pid)
	} else {
		_ = cmd.Run() 
	}
}
