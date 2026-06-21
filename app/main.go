package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// Global map to track active background job PIDs
var backgroundJobs = make(map[int]string)

func main() {
	// FIXED: Removed the invalid non-English characters from os.Stdin
	reader := bufio.NewReader(os.Stdin)

	for {
		// Reap multiple completed background jobs before printing the prompt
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

		// Parse input for background indicator '&'
		isBackground := false
		if strings.HasSuffix(input, "&") {
			isBackground = true
			input = strings.TrimSpace(strings.TrimSuffix(input, "&"))
		}

		if input == "exit 0" {
			os.Exit(0)
		}

		args := strings.Fields(input)
		if len(args) > 0 {
			executeCommand(args[0], args[1:], isBackground, input)
		}
	}
}

func reapBackgroundJobs() {
	for {
		var waitStatus syscall.WaitStatus
		// -1 waits for any child process, WNOHANG makes it non-blocking
		pid, err := syscall.Wait4(-1, &waitStatus, syscall.WNOHANG, nil)

		// Break when no more child processes have exited
		if pid <= 0 || err != nil {
			break
		}

		// FIXED: Removed the unused cmdStr assignment to pass Go's strict compiler rules
		if _, exists := backgroundJobs[pid]; exists {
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
		err := cmd.Start()
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: command not found\n", command)
			return
		}
		backgroundJobs[cmd.Process.Pid] = fullCmd
	} else {
		_ = cmd.Run() // Run foreground process normally
	}
}

