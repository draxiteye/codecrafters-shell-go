package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

type Job struct {
	id        int
	cmd       string
	status    string
	doneShown bool
}

var backgroundJobs = make(map[int]Job)
var jobCounter int

func main() {
	reader := bufio.NewReader(os.Stdin)

	for {
		reapBackgroundJobs()

		fmt.Print("$ ")

		input, err := reader.ReadString('\n')
		if err != nil {
			os.Exit(0)
		}

		input = strings.TrimSpace(input)

		if input == "" {
			continue
		}

		// type builtin
		if strings.HasPrefix(input, "type ") {
			args := strings.Fields(input)

			if len(args) < 2 {
				continue
			}

			switch args[1] {
			case "jobs":
				fmt.Println("jobs is a shell builtin")
			default:
				path, err := exec.LookPath(args[1])
				if err == nil {
					fmt.Printf("%s is %s\n", args[1], path)
				} else {
					fmt.Printf("%s: not found\n", args[1])
				}
			}

			continue
		}

		// jobs builtin
		if input == "jobs" {

			reapBackgroundJobs()

			activeJobs := make(map[int]Job)

			for pid, job := range backgroundJobs {
				if !(job.status == "Done" && job.doneShown) {
					activeJobs[pid] = job
				}
			}

			max1 := -1
			max2 := -1

			for _, job := range activeJobs {
				if job.id > max1 {
					max2 = max1
					max1 = job.id
				} else if job.id > max2 {
					max2 = job.id
				}
			}

			var removePids []int

			for i := 1; i <= jobCounter; i++ {

				var pid int
				var job Job
				found := false

				for p, j := range activeJobs {
					if j.id == i {
						pid = p
						job = j
						found = true
						break
					}
				}

				if !found {
					continue
				}

				marker := " "

				if job.id == max1 {
					marker = "+"
				} else if job.id == max2 {
					marker = "-"
				}

				if job.status == "Done" {

					cleanCmd := strings.TrimSpace(
						strings.TrimSuffix(job.cmd, "&"),
					)

					fmt.Printf("[%d]%s  Done                 %s\n",
						job.id, marker, cleanCmd)

					if job.doneShown {
						removePids = append(removePids, pid)
					} else {
						job.doneShown = true
						backgroundJobs[pid] = job
					}

				} else {

					fmt.Printf("[%d]%s  Running                 %s\n",
						job.id, marker, job.cmd)
				}
			}

			for _, pid := range removePids {
				delete(backgroundJobs, pid)
			}

			continue
		}

		isBackground := false
		originalInput := input

		if strings.HasSuffix(input, "&") {
			isBackground = true
			input = strings.TrimSpace(strings.TrimSuffix(input, "&"))
		}

		if input == "exit 0" {
			os.Exit(0)
		}

		args := strings.Fields(input)

		if len(args) == 0 {
			continue
		}

		executeCommand(args[0], args[1:], isBackground, originalInput)
	}
}

func reapBackgroundJobs() {
	for {
		var status syscall.WaitStatus

		pid, err := syscall.Wait4(
			-1,
			&status,
			syscall.WNOHANG,
			nil,
		)

		if pid <= 0 {
			break
		}

		if err == nil {
			if job, ok := backgroundJobs[pid]; ok {
				job.status = "Done"
				backgroundJobs[pid] = job
			}
		}
	}
}

func executeCommand(
	command string,
	args []string,
	isBackground bool,
	originalInput string,
) {
	var stderrFile *os.File
	var stdoutFile *os.File

	cleanArgs := []string{}

	for i := 0; i < len(args); i++ {

		if i+1 < len(args) {

			switch args[i] {

			case "2>>":
				f, err := os.OpenFile(
					args[i+1],
					os.O_CREATE|os.O_WRONLY|os.O_APPEND,
					0644,
				)
				if err == nil {
					stderrFile = f
				}
				i++
				continue

			case "2>":
				f, err := os.Create(args[i+1])
				if err == nil {
					stderrFile = f
				}
				i++
				continue

			case ">>":
				f, err := os.OpenFile(
					args[i+1],
					os.O_CREATE|os.O_WRONLY|os.O_APPEND,
					0644,
				)
				if err == nil {
					stdoutFile = f
				}
				i++
				continue

			case ">":
				f, err := os.Create(args[i+1])
				if err == nil {
					stdoutFile = f
				}
				i++
				continue
			}
		}

		cleanArgs = append(cleanArgs, args[i])
	}

	cmd := exec.Command(command, cleanArgs...)
	cmd.Stdin = os.Stdin

	if stdoutFile != nil {
		cmd.Stdout = stdoutFile
		defer stdoutFile.Close()
	} else {
		cmd.Stdout = os.Stdout
	}

	if stderrFile != nil {
		cmd.Stderr = stderrFile
		defer stderrFile.Close()
	} else {
		cmd.Stderr = os.Stderr
	}

	if isBackground {

		err := cmd.Start()

		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: command not found\n", command)
			return
		}

		jobCounter++

		pid := cmd.Process.Pid

		backgroundJobs[pid] = Job{
			id:        jobCounter,
			cmd:       originalInput,
			status:    "Running",
			doneShown: false,
		}

		fmt.Printf("[%d] %d\n", jobCounter, pid)
		return
	}

	err := cmd.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: command not found\n", command)
	}
}