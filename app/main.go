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
	jobID    = 0
)

// ---------------- PARSER ----------------

func parseCommand(input string) []string {
	var args []string
	var cur strings.Builder

	inSingle := false
	inDouble := false

	for i := 0; i < len(input); i++ {
		c := input[i]

		if c == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}

		if c == ' ' && !inSingle && !inDouble {
			if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
			continue
		}

		cur.WriteByte(c)
	}

	if cur.Len() > 0 {
		args = append(args, cur.String())
	}

	return args
}

// ---------------- MARKERS ----------------

func getMarkers() map[int]string {
	var running []int

	for _, j := range jobsList {
		if j.status == "Running" {
			running = append(running, j.id)
		}
	}

	max1, max2 := -1, -1
	for _, id := range running {
		if id > max1 {
			max2 = max1
			max1 = id
		} else if id > max2 {
			max2 = id
		}
	}

	markers := make(map[int]string)
	for _, j := range jobsList {
		if j.id == max1 {
			markers[j.id] = "+"
		} else if j.id == max2 {
			markers[j.id] = "-"
		} else {
			markers[j.id] = " "
		}
	}

	return markers
}

// ---------------- REAPER (NEW CORE) ----------------

func reapJobs() {
	mu.Lock()
	defer mu.Unlock()

	markers := getMarkers()

	var remaining []Job

	for _, j := range jobsList {

		if j.status == "Running" &&
			j.cmd.ProcessState != nil &&
			j.cmd.ProcessState.Exited() {

			// mark done + print ONCE
			fmt.Printf("[%d]%s  Done                    %s\n",
				j.id,
				markers[j.id],
				j.command,
			)
			continue
		}

		remaining = append(remaining, j)
	}

	jobsList = remaining
}

// ---------------- MAIN ----------------

func main() {
	reader := bufio.NewReader(os.Stdin)

	for {

		// 🔥 REQUIRED: automatic reaping before prompt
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
			if len(parts) < 2 {
				continue
			}
			dir := parts[1]
			if dir == "~" {
				dir = os.Getenv("HOME")
			}
			_ = os.Chdir(dir)

		case "type":
			target := parts[1]

			builtins := map[string]bool{
				"exit": true, "echo": true, "pwd": true,
				"cd": true, "type": true, "jobs": true,
			}

			if builtins[target] {
				fmt.Println(target, "is a shell builtin")
			} else if path, err := exec.LookPath(target); err == nil {
				fmt.Println(target, "is", path)
			} else {
				fmt.Println(target + ": not found")
			}

		case "jobs":
			reapJobs()

			markers := getMarkers()

			for _, j := range jobsList {
				cmdStr := j.command
				if j.status == "Running" {
					cmdStr += " &"
				}

				fmt.Printf("[%d]%s  %-7s %-24s\n",
					j.id,
					markers[j.id],
					j.status,
					cmdStr,
				)
			}

		default:
			background := false

			if len(parts) > 0 && parts[len(parts)-1] == "&" {
				background = true
				parts = parts[:len(parts)-1]
			}

			path, err := exec.LookPath(parts[0])
			if err != nil {
				fmt.Println(parts[0] + ": command not found")
				continue
			}

			cmd := exec.Command(path, parts[1:]...)
			cmd.Args[0] = parts[0]
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr

			if background {
				jobID++

				mu.Lock()
				jobsList = append(jobsList, Job{
					id:      jobID,
					cmd:     cmd,
					command: strings.Join(parts, " "),
					status:  "Running",
				})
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