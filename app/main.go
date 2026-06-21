package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ── Job tracking ─────────────────────────────────────────────────────────────

type Job struct {
	ID     int
	PID    int
	Cmd    string
	done   chan struct{}
	Output []byte
	mu     sync.Mutex
}

var (
	jobs   []*Job
	jobsMu sync.Mutex
	nextID = 1
)

func addJob(pid int, cmd string) *Job {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	j := &Job{ID: nextID, PID: pid, Cmd: cmd, done: make(chan struct{})}
	nextID++
	jobs = append(jobs, j)
	return j
}

func printAndClearDoneJobs() {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	remaining := jobs[:0]
	for _, j := range jobs {
		select {
		case <-j.done:
			// finished - print output then Done notification
			j.mu.Lock()
			if len(j.Output) > 0 {
				fmt.Printf("%s", j.Output)
			}
			j.mu.Unlock()
			fmt.Printf("[%d]+  Done                    %s\n", j.ID, j.Cmd)
			// do NOT add to remaining - job is fully reaped
		default:
			remaining = append(remaining, j)
		}
	}
	jobs = remaining
}

// ── Quoting / tokeniser ──────────────────────────────────────────────────────

func parseTokens(line string) ([]string, error) {
	var tokens []string
	var cur strings.Builder
	i := 0
	for i < len(line) {
		ch := line[i]
		switch {
		case ch == ' ' || ch == '\t':
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
			i++
		case ch == '\'':
			i++
			for i < len(line) && line[i] != '\'' {
				cur.WriteByte(line[i])
				i++
			}
			if i >= len(line) {
				return nil, fmt.Errorf("unclosed single quote")
			}
			i++
		case ch == '"':
			i++
			for i < len(line) && line[i] != '"' {
				if line[i] == '\\' && i+1 < len(line) {
					next := line[i+1]
					if next == '"' || next == '\\' || next == '$' || next == '`' || next == '\n' {
						i++
					}
				}
				cur.WriteByte(line[i])
				i++
			}
			if i >= len(line) {
				return nil, fmt.Errorf("unclosed double quote")
			}
			i++
		case ch == '\\':
			if i+1 < len(line) {
				i++
				cur.WriteByte(line[i])
				i++
			} else {
				i++
			}
		default:
			cur.WriteByte(ch)
			i++
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens, nil
}

// ── Redirection parser ────────────────────────────────────────────────────────

type redirect struct {
	fd     int
	append bool
	path   string
}

func parseRedirects(tokens []string) (args []string, redirs []redirect, bg bool) {
	i := 0
	for i < len(tokens) {
		t := tokens[i]
		if t == "&" {
			bg = true
			i++
			continue
		}
		fd := 1
		app := false
		rest := ""
		matched := true
		switch {
		case t == ">" || t == "1>":
			fd, app = 1, false
		case t == ">>" || t == "1>>":
			fd, app = 1, true
		case t == "2>":
			fd, app = 2, false
		case t == "2>>":
			fd, app = 2, true
		case strings.HasPrefix(t, "1>>"):
			fd, app, rest = 1, true, t[3:]
		case strings.HasPrefix(t, "2>>"):
			fd, app, rest = 2, true, t[3:]
		case strings.HasPrefix(t, ">>"):
			fd, app, rest = 1, true, t[2:]
		case strings.HasPrefix(t, "1>"):
			fd, app, rest = 1, false, t[2:]
		case strings.HasPrefix(t, "2>"):
			fd, app, rest = 2, false, t[2:]
		case strings.HasPrefix(t, ">"):
			fd, app, rest = 1, false, t[1:]
		default:
			matched = false
		}
		if !matched {
			args = append(args, t)
			i++
			continue
		}
		var path string
		if rest != "" {
			path = rest
		} else {
			i++
			if i >= len(tokens) {
				fmt.Fprintln(os.Stderr, "syntax error: expected filename after redirect")
				return
			}
			path = tokens[i]
		}
		redirs = append(redirs, redirect{fd: fd, append: app, path: path})
		i++
	}
	return
}

// ── PATH lookup ───────────────────────────────────────────────────────────────

func lookupPath(name string) string {
	pathEnv := os.Getenv("PATH")
	for _, dir := range strings.Split(pathEnv, ":") {
		full := filepath.Join(dir, name)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			return full
		}
	}
	return ""
}

// ── Built-ins ─────────────────────────────────────────────────────────────────

var builtins = map[string]bool{
	"exit": true, "echo": true, "type": true,
	"pwd": true, "cd": true, "jobs": true,
}

func runBuiltin(name string, args []string, stdout, stderr io.Writer) {
	switch name {
	case "exit":
		code := 0
		if len(args) > 0 {
			if n, err := strconv.Atoi(args[0]); err == nil {
				code = n
			}
		}
		os.Exit(code)

	case "echo":
		fmt.Fprintln(stdout, strings.Join(args, " "))

	case "type":
		for _, arg := range args {
			if builtins[arg] {
				fmt.Fprintf(stdout, "%s is a shell builtin\n", arg)
			} else if p := lookupPath(arg); p != "" {
				fmt.Fprintf(stdout, "%s is %s\n", arg, p)
			} else {
				fmt.Fprintf(stderr, "%s: not found\n", arg)
			}
		}

	case "pwd":
		wd, err := os.Getwd()
		if err != nil {
			fmt.Fprintln(stderr, err)
		} else {
			fmt.Fprintln(stdout, wd)
		}

	case "cd":
		target := os.Getenv("HOME")
		if len(args) > 0 {
			target = args[0]
		}
		if target == "~" {
			target = os.Getenv("HOME")
		} else if strings.HasPrefix(target, "~/") {
			target = filepath.Join(os.Getenv("HOME"), target[2:])
		}
		if err := os.Chdir(target); err != nil {
			fmt.Fprintf(stderr, "cd: %s: No such file or directory\n", target)
		}

	case "jobs":
		jobsMu.Lock()
		defer jobsMu.Unlock()
		for _, j := range jobs {
			select {
			case <-j.done:
				// Already done - will be reaped at next prompt; show as Done
				fmt.Fprintf(stdout, "[%d]   Done                    %s\n", j.ID, j.Cmd)
			default:
				fmt.Fprintf(stdout, "[%d]   Running                 %s\n", j.ID, j.Cmd)
			}
		}
	}
}

// ── Apply redirections ────────────────────────────────────────────────────────

func openRedirect(r redirect) (*os.File, error) {
	flags := os.O_WRONLY | os.O_CREATE
	if r.append {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	return os.OpenFile(r.path, flags, 0644)
}

// ── Execute a command ─────────────────────────────────────────────────────────

func execute(tokens []string) {
	if len(tokens) == 0 {
		return
	}

	args, redirs, bg := parseRedirects(tokens)
	if len(args) == 0 {
		return
	}

	name := args[0]
	rest := args[1:]

	var stdoutWriter io.Writer = os.Stdout
	var stderrWriter io.Writer = os.Stderr

	var openFiles []*os.File
	defer func() {
		for _, f := range openFiles {
			f.Close()
		}
	}()

	for _, r := range redirs {
		f, err := openRedirect(r)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		openFiles = append(openFiles, f)
		if r.fd == 1 {
			stdoutWriter = f
		} else {
			stderrWriter = f
		}
	}

	if builtins[name] {
		if !bg {
			runBuiltin(name, rest, stdoutWriter, stderrWriter)
			return
		}
		// Run builtin in background via goroutine
		pr, pw, err := os.Pipe()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		job := addJob(os.Getpid(), strings.Join(args, " ")+" &")
		fmt.Printf("[%d] %d\n", job.ID, os.Getpid())
		go func() {
			runBuiltin(name, rest, pw, pw)
			pw.Close()
			out, _ := io.ReadAll(pr)
			pr.Close()
			job.mu.Lock()
			job.Output = out
			job.mu.Unlock()
			close(job.done)
		}()
		return
	}

	path := lookupPath(name)
	if path == "" {
		if _, err := os.Stat(name); err == nil {
			path = name
		} else {
			fmt.Fprintf(os.Stderr, "%s: command not found\n", name)
			return
		}
	}

	cmd := exec.Command(path, rest...)

	if bg {
		pr, pw, err := os.Pipe()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
		cmd.Stdout = pw
		cmd.Stderr = pw
		if err := cmd.Start(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			pw.Close()
			pr.Close()
			return
		}
		pw.Close()
		job := addJob(cmd.Process.Pid, strings.Join(args, " ")+" &")
		fmt.Printf("[%d] %d\n", job.ID, cmd.Process.Pid)
		go func() {
			out, _ := io.ReadAll(pr)
			pr.Close()
			cmd.Wait()
			job.mu.Lock()
			job.Output = out
			job.mu.Unlock()
			close(job.done) // signal completion
		}()
		return
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter
	cmd.Run()
}

// ── TTY detection ─────────────────────────────────────────────────────────────

func isatty(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// ── REPL ──────────────────────────────────────────────────────────────────────

func main() {
	interactive := isatty(os.Stdin)
	scanner := bufio.NewScanner(os.Stdin)

	for {
		printAndClearDoneJobs()

		if interactive {
			fmt.Fprint(os.Stderr, "$ ")
		}

		if !scanner.Scan() {
			// On EOF: wait briefly for any fast background jobs to finish
			time.Sleep(100 * time.Millisecond)
			printAndClearDoneJobs()
			break
		}
		line := scanner.Text()
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		tokens, err := parseTokens(line)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		if len(tokens) == 0 {
			continue
		}

		execute(tokens)
	}
}