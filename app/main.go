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

	inSingleQuote := false
	inDoubleQuote := false

	for i := 0; i < len(input); i++ {
		ch := input[i]

		if inDoubleQuote && ch == '\\' {
			if i+1 < len(input) {
				next := input[i+1]
				if next == '"' || next == '\\' {
					current.WriteByte(next)
					i++
					continue
				}
				current.WriteByte('\\')
				continue
			}
		}

		if !inSingleQuote && !inDoubleQuote && ch == '\\' {
			if i+1 < len(input) {
				current.WriteByte(input[i+1])
				i++
			}
			continue
		}

		switch ch {
		case '\'':
			if !inDoubleQuote {
				inSingleQuote = !inSingleQuote
			} else {
				current.WriteByte(ch)
			}
		case '"':
			if !inSingleQuote {
				inDoubleQuote = !inDoubleQuote
			} else {
				current.WriteByte(ch)
			}
		case ' ', '\t':
			if inSingleQuote || inDoubleQuote {
				current.WriteByte(ch)
			} else {
				if current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
				}
			}
		default:
			current.WriteByte(ch)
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

func markerFor(i int) string {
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
			os.Exit(0)
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := parseCommand(line)
		if len(parts) == 0 {
			continue
		}

		background := false
		if parts[len(parts)-1] == "&" {
			background = true
			parts = parts[:len(parts)-1]
		}

		cmdName := parts[0]

		switch cmdName {

		case "exit":
			os.Exit(0)

		case "echo":
			fmt.Println(strings.Join(parts[1:], " "))

		case "pwd":
			dir, _ := os.Getwd()
			fmt.Println(dir)

		case "cd":
			dir := parts[1]
			if dir == "~" {
				dir = os.Getenv("HOME")
			}
			if err := os.Chdir(dir); err != nil {
				fmt.Printf("cd: %s: No such file or directory\n", parts[1])
			}

		case "type":
			target := parts[1]
			if isBuiltin(target) {
				fmt.Printf("%s is a shell builtin\n", target)
			} else {
				path, err := exec.LookPath(target)
				if err != nil {
					fmt.Printf("%s: not found\n", target)
				} else {
					fmt.Printf("%s is %s\n", target, path)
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
					markerFor(i),
					j.status,
					cmdStr,
				)

				i++
			}

			mu.Unlock()

		default:
			path, err := exec.LookPath(cmdName)
			if err != nil {
				fmt.Printf("%s: command not found\n", cmdName)
				continue
			}

			cmd := exec.Command(path, parts[1:]...)
			cmd.Args[0] = cmdName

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

				cmd.Start()

				fmt.Printf("[%d] %d\n", jobCounter, cmd.Process.Pid)

				go func(j *Job, c *exec.Cmd) {
					_ = c.Wait()
					mu.Lock()
					j.status = "Done"
					mu.Unlock()
				}(&jobsList[idx], cmd)

			} else {
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr
				_ = cmd.Run()
			}
		}
	}
}