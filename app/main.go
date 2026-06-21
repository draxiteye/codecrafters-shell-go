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

// runBuiltin executes a builtin command reading from in and writing to out.
// Called in a goroutine for pipeline segments.
func runBuiltin(args []string, in *os.File, out *os.File, errOut *os.File) {
	switch args[0] {
	case "echo":
		fmt.Fprintln(out, strings.Join(args[1:], " "))
	case "pwd":
		dir, _ := os.Getwd()
		fmt.Fprintln(out, dir)
	case "type":
		if len(args) < 2 {
			return
		}
		target := args[1]
		if isBuiltin(target) {
			fmt.Fprintf(out, "%s is a shell builtin\n", target)
		} else {
			path, err := exec.LookPath(target)
			if err != nil {
				fmt.Fprintf(out, "%s: not found\n", target)
			} else {
				fmt.Fprintf(out, "%s is %s\n", target, path)
			}
		}
	case "exit":
		os.Exit(0)
	}
}

func runPipeline(segments [][]string, finalStdout, finalStderr *os.File) {
	n := len(segments)

	// Create n-1 pipes connecting adjacent segments.
	type pipePair struct{ r, w *os.File }
	pipes := make([]pipePair, n-1)
	for i := range pipes {
		r, w, err := os.Pipe()
		if err != nil {
			fmt.Fprintln(os.Stderr, "pipe:", err)
			return
		}
		pipes[i] = pipePair{r, w}
	}

	// stdin/stdout for each segment.
	segIn := make([]*os.File, n)
	segOut := make([]*os.File, n)
	segIn[0] = os.Stdin
	segOut[n-1] = finalStdout
	for i := 0; i < n-1; i++ {
		segOut[i] = pipes[i].w
		segIn[i+1] = pipes[i].r
	}

	// Track external cmds so we can Wait on them.
	cmds := make([]*exec.Cmd, n)

	// Launch each segment.
	var wg sync.WaitGroup
	for i, seg := range segments {
		if len(seg) == 0 {
			continue
		}
		i, seg := i, seg // capture
		in, out := segIn[i], segOut[i]

		if isBuiltin(seg[0]) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				runBuiltin(seg, in, out, finalStderr)
				// Close the write end so the next command sees EOF.
				if out != finalStdout {
					out.Close()
				}
			}()
		} else {
			path, err := exec.LookPath(seg[0])
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: command not found\n", seg[0])
				// Close our write end so downstream doesn't hang.
				if out != finalStdout {
					out.Close()
				}
				continue
			}
			cmd := exec.Command(path, seg[1:]...)
			cmd.Args[0] = seg[0]
			cmd.Stdin = in
			cmd.Stdout = out
			cmd.Stderr = finalStderr
			cmds[i] = cmd
			if err := cmd.Start(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				if out != finalStdout {
					out.Close()
				}
			}
		}
	}

	// Close all pipe ends in the parent immediately after all processes/goroutines
	// are launched, so EOF propagates correctly through the chain.
	for _, p := range pipes {
		p.w.Close()
		p.r.Close()
	}

	// Wait for external commands concurrently with builtin goroutines to avoid
	// deadlock when a builtin is mid-pipeline and a buffer fills up.
	for _, cmd := range cmds {
		if cmd != nil {
			cmd := cmd
			wg.Add(1)
			go func() {
				defer wg.Done()
				cmd.Wait()
			}()
		}
	}
	wg.Wait()
}


func main() {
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
			for i := range jobsList {
				checkExited(&jobsList[i])
			}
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