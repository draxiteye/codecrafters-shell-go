package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type Job struct {
	id      int
	cmd     *exec.Cmd
	command string
	status  string
}

var jobsList []Job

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

func getMarker(i int) string {
	n := len(jobsList) - 1 - i
	if n == 0 {
		return "+"
	}
	if n == 1 {
		return "-"
	}
	return " "
}

func cleanDoneJobs() {
	newJobs := []Job{}
	for _, j := range jobsList {
		if j.status != "Done" {
			newJobs = append(newJobs, j)
		}
	}
	jobsList = newJobs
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

		var stdoutFile, stderrFile string
		stdoutAppend := false
		stderrAppend := false

		i := 0
		for i < len(parts) {
			switch parts[i] {
			case ">", "1>":
				if i+1 < len(parts) {
					stdoutFile = parts[i+1]
					stdoutAppend = false
					parts = append(parts[:i], parts[i+2:]...)
					continue
				}
			case ">>", "1>>":
				if i+1 < len(parts) {
					stdoutFile = parts[i+1]
					stdoutAppend = true
					parts = append(parts[:i], parts[i+2:]...)
					continue
				}
			case "2>":
				if i+1 < len(parts) {
					stderrFile = parts[i+1]
					stderrAppend = false
					parts = append(parts[:i], parts[i+2:]...)
					continue
				}
			case "2>>":
				if i+1 < len(parts) {
					stderrFile = parts[i+1]
					stderrAppend = true
					parts = append(parts[:i], parts[i+2:]...)
					continue
				}
			}
			i++
		}

		background := false
		if len(parts) > 0 && parts[len(parts)-1] == "&" {
			background = true
			parts = parts[:len(parts)-1]
		}

		stdout := os.Stdout
		stderr := os.Stderr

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

		cmdName := parts[0]

		switch cmdName {

		case "exit":
			os.Exit(0)

		case "echo":
			fmt.Fprintln(stdout, strings.Join(parts[1:], " "))

		case "pwd":
			dir, _ := os.Getwd()
			fmt.Fprintln(stdout, dir)

		case "cd":
			if len(parts) < 2 {
				continue
			}
			dir := parts[1]
			if dir == "~" {
				dir = os.Getenv("HOME")
			}
			if err := os.Chdir(dir); err != nil {
				fmt.Fprintf(stderr, "cd: %s: No such file or directory\n", parts[1])
			}

		case "type":
			if len(parts) < 2 {
				continue
			}

			target := parts[1]

			if isBuiltin(target) {
				fmt.Fprintf(stdout, "%s is a shell builtin\n", target)
				continue
			}

			path, err := exec.LookPath(target)
			if err != nil {
				fmt.Fprintf(stdout, "%s: not found\n", target)
			} else {
				fmt.Fprintf(stdout, "%s is %s\n", target, path)
			}

		case "jobs":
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

				marker := getMarker(i)
				status := fmt.Sprintf("%-24s", j.status)

				cmdStr := j.command
				if j.status == "Running" {
					cmdStr += " &"
				}

				fmt.Printf("[%d]%s  %s%s\n", j.id, marker, status, cmdStr)

				i++
			}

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

				jobsList = append(jobsList, job)

				err := cmd.Start()
				if err == nil {
					jobsList[len(jobsList)-1].cmd = cmd
				}

				fmt.Printf("[%d] %d\n", jobCounter, cmd.Process.Pid)
			} else {
				_ = cmd.Run()
			}
		}
	}
}