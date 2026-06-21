package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

type Job struct {
	id      int
	cmd     *exec.Cmd
	command string
	done    bool
}

var (
	backgroundJobs []Job
	nextJobId      = 1
	mu             sync.Mutex
)

func main() {
	scanner := bufio.NewScanner(os.Stdin)

	builtins := map[string]bool{
		"echo": true,
		"exit": true,
		"type": true,
		"pwd":  true,
		"cd":   true,
		"jobs": true,
	}

	for {
		reapCompletedJobs()

		fmt.Print("$ ")
		if !scanner.Scan() {
			return
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		args := parseArgument(line)
		if len(args) == 0 {
			continue
		}

		switch args[0] {

		case "exit":
			return

		case "echo":
			fmt.Println(strings.Join(args[1:], " "))

		case "pwd":
			dir, _ := os.Getwd()
			fmt.Println(dir)

		case "cd":
			target := ""
			if len(args) > 1 {
				target = args[1]
			}
			if target == "" || target == "~" {
				target = os.Getenv("HOME")
			}
			_ = os.Chdir(target)

		case "type":
			if len(args) > 1 {
				if builtins[args[1]] {
					fmt.Printf("%s is a shell builtin\n", args[1])
				} else if p := getPath(args[1]); p != "" {
					fmt.Printf("%s is %s\n", args[1], p)
				} else {
					fmt.Printf("%s: not found\n", args[1])
				}
			}

		case "jobs":
			printJobs()

		default:
			execExternal(line, args)
		}
	}
}

func execExternal(raw string, args []string) {
	background := false

	// detect &
	if len(args) > 1 && args[len(args)-1] == "&" {
		background = true
		args = args[:len(args)-1]
	}

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir, _ = os.Getwd()

	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: command not found\n", args[0])
		return
	}

	if background {
		mu.Lock()
		job := Job{
			id:      nextJobId,
			cmd:     cmd,
			command: raw, // IMPORTANT: keep original including &
			done:    false,
		}
		nextJobId++
		backgroundJobs = append(backgroundJobs, job)
		mu.Unlock()

		fmt.Printf("[%d] %d\n", job.id, cmd.Process.Pid)
	} else {
		_ = cmd.Wait()
	}
}

func reapCompletedJobs() {
	mu.Lock()
	defer mu.Unlock()

	for i := range backgroundJobs {
		j := &backgroundJobs[i]

		if j.done || j.cmd.Process == nil {
			continue
		}

		// non-blocking check if process is dead
		if err := j.cmd.Process.Signal(syscall.Signal(0)); err != nil {
			j.done = true
			fmt.Printf("[%d] Done %s\n", j.id, j.command)
		}
	}
}

func printJobs() {
	mu.Lock()
	defer mu.Unlock()

	for i := range backgroundJobs {
		j := backgroundJobs[i]

		status := "Running"
		if j.done {
			status = "Done"
		}

		marker := " "
		if i == len(backgroundJobs)-1 {
			marker = "+"
		} else if i == len(backgroundJobs)-2 {
			marker = "-"
		}

		// STRICT formatting required by tester
		fmt.Printf("[%d]%s %-7s %s\n",
			j.id,
			marker,
			status,
			j.command,
		)
	}
}

func getPath(cmd string) string {
	path := os.Getenv("PATH")
	for _, dir := range strings.Split(path, ":") {
		full := filepath.Join(dir, cmd)
		if info, err := os.Stat(full); err == nil && info.Mode()&0111 != 0 {
			return full
		}
	}
	return ""
}

func parseArgument(s string) []string {
	var res []string
	var cur strings.Builder
	inS, inD := false, false

	for i := 0; i < len(s); i++ {
		c := s[i]

		if inS {
			if c == '\'' {
				inS = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}

		if inD {
			if c == '"' {
				inD = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}

		if c == ' ' {
			if cur.Len() > 0 {
				res = append(res, cur.String())
				cur.Reset()
			}
		} else if c == '\'' {
			inS = true
		} else if c == '"' {
			inD = true
		} else {
			cur.WriteByte(c)
		}
	}

	if cur.Len() > 0 {
		res = append(res, cur.String())
	}

	return res
}