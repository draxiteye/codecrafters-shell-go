package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"sort"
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
	var cur strings.Builder

	inSingle := false
	inDouble := false

	for i := 0; i < len(input); i++ {
		c := input[i]

		if inDouble && c == '\\' {
			if i+1 < len(input) {
				n := input[i+1]
				if n == '"' || n == '\\' {
					cur.WriteByte(n)
					i++
					continue
				}
			}
		}

		if !inSingle && !inDouble && c == '\\' {
			if i+1 < len(input) {
				cur.WriteByte(input[i+1])
				i++
			}
			continue
		}

		switch c {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			} else {
				cur.WriteByte(c)
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			} else {
				cur.WriteByte(c)
			}
		case ' ', '\t':
			if inSingle || inDouble {
				cur.WriteByte(c)
			} else {
				if cur.Len() > 0 {
					args = append(args, cur.String())
					cur.Reset()
				}
			}
		default:
			cur.WriteByte(c)
		}
	}

	if cur.Len() > 0 {
		args = append(args, cur.String())
	}

	return args
}

func isBuiltin(s string) bool {
	switch s {
	case "echo", "pwd", "cd", "type", "exit", "jobs":
		return true
	}
	return false
}

func main() {
	reader := bufio.NewReader(os.Stdin)
	jobID := 0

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

				if j.status == "Running" && j.cmd.ProcessState != nil && j.cmd.ProcessState.Exited() {
					j.status = "Done"
				}

				if j.status == "Done" {
					fmt.Printf("[%d]+  Done                    %s\n", j.id, j.command)
					jobsList = append(jobsList[:i], jobsList[i+1:]...)
					continue
				}

				i++
			}

			s := make([]Job, len(jobsList))
			copy(s, jobsList)

			sort.Slice(s, func(i, j int) bool {
				return s[i].id < s[j].id
			})

			for i := 0; i < len(s); i++ {
				marker := " "
				if len(s) > 0 && i == len(s)-1 {
					marker = "+"
				}
				if len(s) > 1 && i == len(s)-2 {
					marker = "-"
				}

				cmdStr := s[i].command
				if s[i].status == "Running" {
					cmdStr += " &"
				}

				fmt.Printf("[%d]%s  %-24s%s\n",
					s[i].id,
					marker,
					s[i].status,
					cmdStr,
				)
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
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr

			if background {
				jobID++

				job := Job{
					id:      jobID,
					cmd:     cmd,
					command: strings.Join(parts, " "),
					status:  "Running",
				}

				mu.Lock()
				jobsList = append(jobsList, job)
				idx := len(jobsList) - 1
				mu.Unlock()

				if err := cmd.Start(); err == nil {
					fmt.Printf("[%d] %d\n", jobID, cmd.Process.Pid)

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