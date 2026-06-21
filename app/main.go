package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

type Job struct {
	id          int
	cmd         *exec.Cmd
	commandLine string
	status      string // "Running" or "Done"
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

	if args[len(args)-1] == "&" {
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
		job := Job{
			id:          nextJobId,
			cmd:         cmd,
			commandLine: strings.TrimSpace(strings.TrimSuffix(raw, "&")),
			status:      "Running",
		}
		nextJobId++

		mu.Lock()
		backgroundJobs = append(backgroundJobs, job)
		mu.Unlock()

		fmt.Printf("[%d] %d\n", job.id, cmd.Process.Pid)

		// 🔥 KEY FIX: wait in background
		go func(jid int, c *exec.Cmd) {
			_ = c.Wait()

			mu.Lock()
			defer mu.Unlock()

			for i := range backgroundJobs {
				if backgroundJobs[i].id == jid {
					backgroundJobs[i].status = "Done"
					break
				}
			}
		}(job.id, cmd)

	} else {
		_ = cmd.Wait()
	}
}

func printJobs() {
	mu.Lock()
	defer mu.Unlock()

	for i := range backgroundJobs {
		j := backgroundJobs[i]

		marker := " "
		if i == len(backgroundJobs)-1 {
			marker = "+"
		} else if i == len(backgroundJobs)-2 {
			marker = "-"
		}

		// spacing matters for tester
		fmt.Printf("[%d]%s %-7s %s\n", j.id, marker, j.status, j.commandLine)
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