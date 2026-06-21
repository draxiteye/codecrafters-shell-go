package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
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

func marker(i int) string {
	n := len(jobsList) - 1 - i
	if n == 0 {
		return "+"
	}
	if n == 1 {
		return "-"
	}
	return " "
}

func main() {
	reader := bufio.NewReader(os.Stdin)
	jobCounter := 0

	for {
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
			i := 0
			for i < len(jobsList) {
				j := &jobsList[i]

				if j.status == "Running" {
					if j.cmd.ProcessState != nil && j.cmd.ProcessState.Exited() {
						j.status = "Done"
					}
				}

				if j.status == "Done" {
					fmt.Printf("[%d]+  Done                    %s\n", j.id, j.command)
					jobsList = append(jobsList[:i], jobsList[i+1:]...)
					continue
				}

				cmdStr := j.command
				if j.status == "Running" {
					cmdStr += " &"
				}

				fmt.Printf("[%d]%s  %-24s%s\n",
					j.id,
					marker(i),
					j.status,
					cmdStr,
				)

				i++
			}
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
				jobCounter++

				job := Job{
					id:      jobCounter,
					cmd:     cmd,
					command: strings.Join(parts, " "),
					status:  "Running",
				}

				mu.Lock()
				jobsList = append(jobsList, job)
				idx := len(jobsList) - 1
				mu.Unlock()

				if err := cmd.Start(); err == nil {
					fmt.Printf("[%d] %d\n", jobCounter, cmd.Process.Pid)

					go func(j *Job, c *exec.Cmd) {
						_ = c.Wait()
						mu.Lock()
						j.status = "Done"
						mu.Unlock()
					}(&jobsList[idx], cmd)
				}

			} else {
				_ = cmd.Run()
			}
		}
	}
}
