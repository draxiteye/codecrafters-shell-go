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

// ---------------- COMMAND PARSER ----------------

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

// ---------------- MARKER LOGIC ----------------

func getMarkers() map[int]string {
	type pair struct{ id int }

	running := []int{}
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

// ---------------- MAIN ----------------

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

		cmdName := parts[0]

		switch cmdName {

		// ---------------- EXIT ----------------
		case "exit":
			os.Exit(0)

		// ---------------- ECHO ----------------
		case "echo":
			fmt.Println(strings.Join(parts[1:], " "))

		// ---------------- PWD ----------------
		case "pwd":
			dir, _ := os.Getwd()
			fmt.Println(dir)

		// ---------------- CD ----------------
		case "cd":
			if len(parts) < 2 {
				continue
			}
			dir := parts[1]
			if dir == "~" {
				dir = os.Getenv("HOME")
			}
			_ = os.Chdir(dir)

		// ---------------- TYPE ----------------
		case "type":
			if len(parts) < 2 {
				continue
			}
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

		// ---------------- JOBS ----------------
		case "jobs":
			mu.Lock()

			markers := getMarkers()

			// detect finished jobs first
			for i := range jobsList {
				j := &jobsList[i]
				if j.status == "Running" && j.cmd.ProcessState != nil && j.cmd.ProcessState.Exited() {
					j.status = "Done"
				}
			}

			// print all jobs (Done appears once)
			for _, j := range jobsList {
				cmdStr := j.command
				if j.status == "Running" {
					cmdStr += " &"
				}

				fmt.Printf("[%d]%s  %-7s %-24s%s\n",
					j.id,
					markers[j.id],
					j.status,
					cmdStr,
					"",
				)
			}

			// remove Done jobs after printing
			filtered := jobsList[:0]
			for _, j := range jobsList {
				if j.status != "Done" {
					filtered = append(filtered, j)
				}
			}
			jobsList = filtered

			mu.Unlock()

		// ---------------- EXTERNAL COMMANDS ----------------
		default:
			path, err := exec.LookPath(cmdName)
			if err != nil {
				fmt.Println(cmdName + ": command not found")
				continue
			}

			cmd := exec.Command(path, parts[1:]...)
			cmd.Args[0] = cmdName
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr

			// background job
			if len(parts) > 1 && parts[len(parts)-1] == "&" {
				parts = parts[:len(parts)-1]

				jobID++

				mu.Lock()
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