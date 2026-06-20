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
	done    bool
}

var (
	jobsList []Job
	jobID    int
	mu       sync.Mutex
)

func parseCommand(input string) []string {
	var args []string
	var cur strings.Builder

	inSingle := false
	inDouble := false

	for i := 0; i < len(input); i++ {
		c := input[i]

		if inDouble && c == '\\' && i+1 < len(input) {
			n := input[i+1]
			if n == '"' || n == '\\' {
				cur.WriteByte(n)
				i++
				continue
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
			target := parts[1]
			if target == "~" {
				target = os.Getenv("HOME")
			}
			if err := os.Chdir(target); err != nil {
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

			doneIdx := []int{}

			for i := range jobsList {
				j := &jobsList[i]

				if j.status == "Running" && j.done {
					j.status = "Done"
				}

				if j.status == "Done" {
					doneIdx = append(doneIdx, i)
				}
			}

			for _, i := range doneIdx {
				j := jobsList[i]
				fmt.Printf("[%d]+  Done                    %s\n", j.id, j.command)
			}

			newList := make([]Job, 0, len(jobsList))
			for i := range jobsList {
				skip := false
				for _, di := range doneIdx {
					if i == di {
						skip = true
						break
					}
				}
				if !skip {
					newList = append(newList, jobsList[i])
				}
			}
			jobsList = newList

			max1, max2 := -1, -1
			for _, j := range jobsList {
				if j.id > max1 {
					max2 = max1
					max1 = j.id
				} else if j.id > max2 {
					max2 = j.id
				}
			}

			for _, j := range jobsList {
				marker := " "
				if j.id == max1 {
					marker = "+"
				} else if j.id == max2 {
					marker = "-"
				}

				cmdStr := j.command
				if j.status == "Running" {
					cmdStr += " &"
				}

				fmt.Printf("[%d]%s  %-24s%s\n",
					j.id,
					marker,
					j.status,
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

			if background {
				jobID++

				cmd := exec.Command(path, parts[1:]...)
				cmd.Args[0] = cmdName
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr

				mu.Lock()

				job := Job{
					id:      jobID,
					cmd:     cmd,
					command: strings.Join(parts, " "),
					status:  "Running",
					done:    false,
				}

				jobsList = append(jobsList, job)
				idx := len(jobsList) - 1

				mu.Unlock()

				if err := cmd.Start(); err == nil {
					fmt.Printf("[%d] %d\n", jobID, cmd.Process.Pid)

					go func(i int, c *exec.Cmd) {
						_ = c.Wait()
						mu.Lock()
						jobsList[i].done = true
						mu.Unlock()
					}(idx, cmd)
				}

			} else {
				cmd := exec.Command(path, parts[1:]...)
				cmd.Args[0] = cmdName
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr
				_ = cmd.Run()
			}
		}
	}
}