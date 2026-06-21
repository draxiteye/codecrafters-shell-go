package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
)

type Job struct {
	id      int
	cmd     *exec.Cmd
	command string
	status  string
}

var (
	jobsList []Job
	mu       sync.Mutex
)

func parseCommand(input string) []string {
	var args []string
	var current strings.Builder

	inSingle := false
	inDouble := false

	for i := 0; i < len(input); i++ {
		c := input[i]

		if inDouble && c == '\\' {
			if i+1 < len(input) {
				n := input[i+1]
				if n == '"' || n == '\\' {
					current.WriteByte(n)
					i++
					continue
				}
				current.WriteByte('\\')
				continue
			}
		}

		if !inSingle && !inDouble && c == '\\' {
			if i+1 < len(input) {
				current.WriteByte(input[i+1])
				i++
			}
			continue
		}

		switch c {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			} else {
				current.WriteByte(c)
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			} else {
				current.WriteByte(c)
			}
		case ' ', '\t':
			if inSingle || inDouble {
				current.WriteByte(c)
			} else {
				if current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
				}
			}
		default:
			current.WriteByte(c)
		}
	}

	if current.Len() > 0 {
		args = append(args, current.String())
	}

	return args
}

func isBuiltin(cmd string) bool {
	switch cmd {
	case "exit", "echo", "pwd", "cd", "type", "jobs":
		return true
	}
	return false
}

// checkExited does a non-blocking waitpid on a single job and marks it Done if
// the process has exited. Caller must hold mu.
func checkExited(j *Job) {
	if j.status != "Running" || j.cmd.Process == nil {
		return
	}
	var ws syscall.WaitStatus
	pid, err := syscall.Wait4(j.cmd.Process.Pid, &ws, syscall.WNOHANG, nil)
	if err == nil && pid == j.cmd.Process.Pid && (ws.Exited() || ws.Signaled()) {
		j.status = "Done"
	}
}

func marker(n, i int) string {
	switch n - 1 - i {
	case 0:
		return "+"
	case 1:
		return "-"
	default:
		return " "
	}
}

// reapJobs is called before each prompt. It checks all jobs, prints Done lines
// for completed ones, and removes them from the table.
func reapJobs() {
	mu.Lock()
	defer mu.Unlock()

	for i := range jobsList {
		checkExited(&jobsList[i])
	}

	n := len(jobsList)
	var surviving []Job
	for i := 0; i < n; i++ {
		j := jobsList[i]
		if j.status == "Done" {
			fmt.Printf("[%d]%s  Done                    %s\n", j.id, marker(n, i), j.command)
		} else {
			surviving = append(surviving, j)
		}
	}
	jobsList = surviving
}

func nextJobID() int {
	if len(jobsList) == 0 {
		return 1
	}
	max := 0
	for _, j := range jobsList {
		if j.id > max {
			max = j.id
		}
	}
	return max + 1
}

// splitPipeline splits a token list on bare "|" tokens, returning the segments.
// A single segment means no pipe.
func splitPipeline(parts []string) [][]string {
	var segments [][]string
	var cur []string
	for _, p := range parts {
		if p == "|" {
			segments = append(segments, cur)
			cur = nil
		} else {
			cur = append(cur, p)
		}
	}
	segments = append(segments, cur)
	return segments
}

// runPipeline executes two or more commands connected by pipes, foreground only.
// stdout/stderr redirection on the last segment is honoured.
func runPipeline(segments [][]string, finalStdout, finalStderr *os.File) {
	n := len(segments)
	cmds := make([]*exec.Cmd, n)
	pipes := make([]*os.File, n-1) // write ends; read end passed to next cmd

	// Build read ends so we can close them in the parent after Start.
	var readers []*os.File

	for i, seg := range segments {
		if len(seg) == 0 {
			continue
		}
		path, err := exec.LookPath(seg[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: command not found\n", seg[0])
			return
		}
		cmd := exec.Command(path, seg[1:]...)
		cmd.Args[0] = seg[0]
		cmds[i] = cmd
	}

	// Wire up pipes between adjacent commands.
	for i := 0; i < n-1; i++ {
		r, w, err := os.Pipe()
		if err != nil {
			fmt.Fprintln(os.Stderr, "pipe:", err)
			return
		}
		pipes[i] = w
		readers = append(readers, r)
		cmds[i].Stdout = w
		cmds[i+1].Stdin = r
	}

	// First command reads from shell stdin; last writes to final stdout/stderr.
	cmds[0].Stdin = os.Stdin
	cmds[n-1].Stdout = finalStdout
	cmds[n-1].Stderr = finalStderr
	// Middle commands inherit stderr.
	for i := 0; i < n-1; i++ {
		cmds[i].Stderr = os.Stderr
	}

	// Start all commands.
	for _, cmd := range cmds {
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
	}

	// Close write ends and read ends in the parent so EOF propagates correctly.
	for _, w := range pipes {
		w.Close()
	}
	for _, r := range readers {
		r.Close()
	}

	// Wait for all commands to finish.
	for _, cmd := range cmds {
		cmd.Wait()
	}
}


	reader := bufio.NewReader(os.Stdin)

	for {
		reapJobs()
		fmt.Print("$ ")

		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := parseCommand(line)
		if len(parts) == 0 {
			continue
		}

		var stdoutFile, stderrFile string
		stdoutAppend := false
		stderrAppend := false

		for i := 0; i < len(parts); i++ {
			switch parts[i] {
			case ">", "1>":
				if i+1 < len(parts) {
					stdoutFile = parts[i+1]
					parts = append(parts[:i], parts[i+2:]...)
					i--
				}
			case ">>", "1>>":
				if i+1 < len(parts) {
					stdoutFile = parts[i+1]
					stdoutAppend = true
					parts = append(parts[:i], parts[i+2:]...)
					i--
				}
			case "2>":
				if i+1 < len(parts) {
					stderrFile = parts[i+1]
					parts = append(parts[:i], parts[i+2:]...)
					i--
				}
			case "2>>":
				if i+1 < len(parts) {
					stderrFile = parts[i+1]
					stderrAppend = true
					parts = append(parts[:i], parts[i+2:]...)
					i--
				}
			}
		}

		background := false
		if len(parts) > 0 && parts[len(parts)-1] == "&" {
			background = true
			parts = parts[:len(parts)-1]
		}

		if len(parts) == 0 {
			continue
		}

		// Pipeline detection: if any token is "|", run as pipeline.
		segments := splitPipeline(parts)
		if len(segments) > 1 {
			var fout, ferr *os.File = os.Stdout, os.Stderr
			if stdoutFile != "" {
				var f *os.File
				if stdoutAppend {
					f, _ = os.OpenFile(stdoutFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
				} else {
					f, _ = os.Create(stdoutFile)
				}
				if f != nil {
					fout = f
					defer f.Close()
				}
			}
			if stderrFile != "" {
				var f *os.File
				if stderrAppend {
					f, _ = os.OpenFile(stderrFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
				} else {
					f, _ = os.Create(stderrFile)
				}
				if f != nil {
					ferr = f
					defer f.Close()
				}
			}
			runPipeline(segments, fout, ferr)
			continue
		}

		cmdName := parts[0]

		var stdout = os.Stdout
		var stderr = os.Stderr

		if stdoutFile != "" {
			var f *os.File
			var err error
			if stdoutAppend {
				f, err = os.OpenFile(stdoutFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
			} else {
				f, err = os.Create(stdoutFile)
			}
			if err == nil {
				stdout = f
				defer f.Close()
			}
		}

		if stderrFile != "" {
			var f *os.File
			var err error
			if stderrAppend {
				f, err = os.OpenFile(stderrFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
			} else {
				f, err = os.Create(stderrFile)
			}
			if err == nil {
				stderr = f
				defer f.Close()
			}
		}

		switch cmdName {

		case "exit":
			os.Exit(0)

		case "echo":
			fmt.Fprintln(stdout, strings.Join(parts[1:], " "))

		case "pwd":
			dir, _ := os.Getwd()
			fmt.Fprintln(stdout, dir)

		case "cd":
			dir := parts[1]
			if dir == "~" {
				dir = os.Getenv("HOME")
			}
			if err := os.Chdir(dir); err != nil {
				fmt.Fprintf(stderr, "cd: %s: No such file or directory\n", parts[1])
			}

		case "type":
			target := parts[1]
			if isBuiltin(target) {
				fmt.Fprintf(stdout, "%s is a shell builtin\n", target)
			} else {
				path, err := exec.LookPath(target)
				if err != nil {
					fmt.Fprintf(stdout, "%s: not found\n", target)
				} else {
					fmt.Fprintf(stdout, "%s is %s\n", target, path)
				}
			}

		case "jobs":
			mu.Lock()
			// Update statuses with non-blocking waitpid.
			for i := range jobsList {
				checkExited(&jobsList[i])
			}

			// Print all jobs in order (Running and Done mixed by position),
			// markers based on the full current list. Collect survivors.
			n := len(jobsList)
			var surviving []Job
			for i := 0; i < n; i++ {
				j := jobsList[i]
				m := marker(n, i)
				if j.status == "Done" {
					fmt.Printf("[%d]%s  Done                    %s\n", j.id, m, j.command)
				} else {
					fmt.Printf("[%d]%s  %-24s%s\n", j.id, m, j.status, j.command+" &")
					surviving = append(surviving, j)
				}
			}
			jobsList = surviving
			mu.Unlock()

		default:
			path, err := exec.LookPath(cmdName)
			if err != nil {
				fmt.Fprintf(stderr, "%s: command not found\n", cmdName)
				continue
			}

			cmd := exec.Command(path, parts[1:]...)
			cmd.Args[0] = cmdName
			cmd.Stdout = stdout
			cmd.Stderr = stderr

			if background {
				mu.Lock()
				jobID := nextJobID()
				job := Job{
					id:      jobID,
					cmd:     cmd,
					command: strings.Join(parts, " "),
					status:  "Running",
				}
				jobsList = append(jobsList, job)
				mu.Unlock()

				if err := cmd.Start(); err == nil {
					fmt.Printf("[%d] %d\n", jobID, cmd.Process.Pid)
				}

			} else {
				_ = cmd.Run()
			}
		}
	}
}