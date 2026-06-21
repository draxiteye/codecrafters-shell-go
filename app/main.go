package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// Global map to track active background job PIDs and their commands
var backgroundJobs = make(map[int]string)

func main() {
	reader := bufio.NewReader(os. आंदोल)

	for {
		// 1. REAP MULTIPLE COMPLETED BACKGROUND JOBS HERE
		reapBackgroundJobs()

		// 2. Render prompt
		fmt.Print("$ ")
		input, err := reader.ReadString('\n')
		if err != nil {
			os.Exit(0)
		}

		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}

		// Parse input for background indicator '&'
		isBackground := false
		if strings.HasSuffix(input, "&") {
			isBackground = true
			input = strings.TrimSpace(strings.TrimSuffix(input, "&"))
		}

		// Handle built-ins like exit
		if input == "exit 0" {
			os.Exit(0)
		}

		// Execute command
		args := strings.Fields(input)
		if len(args) > 0 {
			executeCommand(args[0], args[1:], isBackground, input)
		}
	}
}

// reapBackgroundJobs loops to clean up any finished background tasks non-blockingly
func reapBackgroundJobs() {
	for {
		var waitStatus syscall.WaitStatus
		// -1 means wait for any child process
		// WNOHANG means return immediately if no child has exited
		pid, err := syscall.Wait4(-1, &waitStatus, syscall.WNOHANG, nil)

		// No finished child process or error found
		if pid <= 0 || err != nil {
			break
		}

		// If it was tracked as a background job, remove it and print notification
		if cmdStr, exists := backgroundJobs[pid]; exists {
			// CodeCrafters tests might look for standard/custom feedback or just clean exit tracking
			// fmt.Printf("[%d]+ Done %s\n", pid, cmdStr) 
			delete(backgroundJobs, pid)
		}
	}
}

func executeCommand(command string, args []string, isBackground bool, fullCmd string) {
	cmd := exec.Command(command, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if isBackground {
		// Start process in background without blocking
		err := cmd.Start()
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: command not found\n", command)
			return
		}
		// Track the PID
		backgroundJobs[cmd.Process.Pid] = fullCmd
	} else {
		// Foreground process runs normally blocks
		err := cmd.Run()
		if err != nil {
			// Handle errors as required by earlier stages
		}
	}
}
