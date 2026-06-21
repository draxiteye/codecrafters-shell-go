package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

type Job struct {
	ID        int
	PID       int
	Command   string
	Status    string
	DoneShown bool
}

var jobs []Job
var nextJobID = 1

func parseLine(s string) []string {
	var args []string
	var cur strings.Builder
	inSingle := false
	inDouble := false

	for i := 0; i < len(s); i++ {
		ch := s[i]

		if inSingle {
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(ch)
			}
			continue
		}

		if inDouble {
			if ch == '"' {
				inDouble = false
				continue
			}
			if ch == '\\' && i+1 < len(s) {
				n := s[i+1]
				if n == '"' || n == '\\' || n == '$' || n == '`' {
					cur.WriteByte(n)
					i++
					continue
				}
			}
			cur.WriteByte(ch)
			continue
		}

		switch ch {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '\\':
			if i+1 < len(s) {
				cur.WriteByte(s[i+1])
				i++
			}
		case ' ', '\t':
			if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(ch)
		}
	}

	if cur.Len() > 0 {
		args = append(args, cur.String())
	}
	return args
}

func reapJobs() {
	for {
		var st syscall.WaitStatus
		pid, _ := syscall.Wait4(-1, &st, syscall.WNOHANG, nil)
		if pid <= 0 {
			break
		}
		for i := range jobs {
			if jobs[i].PID == pid {
				jobs[i].Status = "Done"
			}
		}
	}
}

func main() {
	r := bufio.NewReader(os.Stdin)

	for {
		reapJobs()
		fmt.Print("$ ")

		line, err := r.ReadString('\n')
		if err != nil {
			return
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		if line == "jobs" {
			showJobs()
			continue
		}

		bg := false
		if strings.HasSuffix(line, "&") {
			bg = true
			line = strings.TrimSpace(strings.TrimSuffix(line, "&"))
		}

		args := parseLine(line)
		if len(args) == 0 {
			continue
		}

		runCommand(args, bg, line)
	}
}

func showJobs() {
	active := []int{}
	for i := range jobs {
		if !(jobs[i].Status == "Done" && jobs[i].DoneShown) {
			active = append(active, i)
		}
	}

	max1, max2 := -1, -1
	for _, idx := range active {
		id := jobs[idx].ID
		if id > max1 {
			max2 = max1
			max1 = id
		} else if id > max2 {
			max2 = id
		}
	}

	var remove []int

	for _, idx := range active {
		j := &jobs[idx]

		marker := " "
		if j.ID == max1 {
			marker = "+"
		} else if j.ID == max2 {
			marker = "-"
		}

		cmd := strings.TrimSpace(strings.TrimSuffix(j.Command, "&"))

		fmt.Printf("[%d]%s  %-22s %s\n", j.ID, marker, j.Status, cmd)

		if j.Status == "Done" {
			if j.DoneShown {
				remove = append(remove, idx)
			} else {
				j.DoneShown = true
			}
		}
	}

	for i := len(remove) - 1; i >= 0; i-- {
		idx := remove[i]
		jobs = append(jobs[:idx], jobs[idx+1:]...)
	}
}

func runCommand(args []string, bg bool, original string) {
	switch args[0] {
	case "exit":
		os.Exit(0)

	case "echo":
		fmt.Println(strings.Join(args[1:], " "))
		return

	case "pwd":
		wd, _ := os.Getwd()
		fmt.Println(wd)
		return

	case "cd":
		if len(args) < 2 {
			return
		}
		target := args[1]
		if target == "~" {
			target = os.Getenv("HOME")
		}
		if err := os.Chdir(target); err != nil {
			fmt.Printf("cd: %s: No such file or directory\n", args[1])
		}
		return

	case "type":
		if len(args) < 2 {
			return
		}
		t := args[1]
		switch t {
		case "echo", "exit", "type", "pwd", "cd", "jobs":
			fmt.Printf("%s is a shell builtin\n", t)
		default:
			if p, err := exec.LookPath(t); err == nil {
				fmt.Printf("%s is %s\n", t, p)
			} else {
				fmt.Printf("%s: not found\n", t)
			}
		}
		return
	}

	var stdout io.Writer = os.Stdout
	var stderr io.Writer = os.Stderr

	clean := []string{}
	for i := 0; i < len(args); i++ {
		if i+1 < len(args) {
			switch args[i] {
			case ">", "1>":
				f, _ := os.Create(args[i+1])
				stdout = f
				i++
				continue
			case ">>", "1>>":
				f, _ := os.OpenFile(args[i+1], os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
				stdout = f
				i++
				continue
			case "2>":
				f, _ := os.Create(args[i+1])
				stderr = f
				i++
				continue
			case "2>>":
				f, _ := os.OpenFile(args[i+1], os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
				stderr = f
				i++
				continue
			}
		}
		clean = append(clean, args[i])
	}

	cmd := exec.Command(clean[0], clean[1:]...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.Stdin = os.Stdin

	if bg {
		if err := cmd.Start(); err != nil {
			fmt.Printf("%s: command not found\n", clean[0])
			return
		}

		jobs = append(jobs, Job{
			ID:      nextJobID,
			PID:     cmd.Process.Pid,
			Command: original + " &",
			Status:  "Running",
		})

		fmt.Printf("[%d] %d\n", nextJobID, cmd.Process.Pid)
		nextJobID++
		return
	}

	err := cmd.Run()
	if err != nil {
		if _, ok := err.(*exec.ExitError); ok {
			return
		}
		if _, e := exec.LookPath(filepath.Base(clean[0])); e != nil {
			fmt.Printf("%s: command not found\n", clean[0])
		}
	}
}
