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
	id     int
	pid    int
	cmd    string
	status string
	cmdObj *exec.Cmd
}

var (
	jobs      = make(map[int]*Job)
	nextJobID = 1
	mu        sync.Mutex
)

func parse(input string) []string {
	var res []string
	var cur strings.Builder
	inS, inD := false, false

	for i := 0; i < len(input); i++ {
		c := input[i]

		if c == '\\' && !inS {
			if i+1 < len(input) {
				cur.WriteByte(input[i+1])
				i++
			}
			continue
		}

		switch c {
		case '\'':
			if !inD {
				inS = !inS
				continue
			}
			cur.WriteByte(c)
		case '"':
			if !inS {
				inD = !inD
				continue
			}
			cur.WriteByte(c)
		case ' ', '\t':
			if inS || inD {
				cur.WriteByte(c)
			} else if cur.Len() > 0 {
				res = append(res, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}

	if cur.Len() > 0 {
		res = append(res, cur.String())
	}

	return res
}

func checkJobs() {
	mu.Lock()
	defer mu.Unlock()

	for _, j := range jobs {
		if j.status == "Running" && j.cmdObj.ProcessState != nil {
			j.status = "Done"
		}
	}
}

func printJobs() {
	mu.Lock()
	defer mu.Unlock()

	type J struct {
		id int
		j  *Job
	}

	var list []J
	for _, j := range jobs {
		list = append(list, J{j.id, j})
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].id < list[j].id
	})

	if len(list) == 0 {
		return
	}

	latest := list[len(list)-1].id
	second := -1
	if len(list) >= 2 {
		second = list[len(list)-2].id
	}

	for _, x := range list {
		j := x.j

		marker := " "
		if j.id == latest {
			marker = "+"
		} else if j.id == second {
			marker = "-"
		}

		status := j.status
		if status == "Running" {
			fmt.Printf("[%d]%s  Running                 %s &\n", j.id, marker, j.cmd)
		} else {
			fmt.Printf("[%d]%s  Done                    %s\n", j.id, marker, j.cmd)
			delete(jobs, j.id)
		}
	}
}

func startBackground(parts []string) {
	cmd := exec.Command(parts[0], parts[1:]...)
	err := cmd.Start()
	if err != nil {
		return
	}

	mu.Lock()
	id := nextJobID
	nextJobID++
	jobs[id] = &Job{
		id:     id,
		pid:    cmd.Process.Pid,
		cmd:    strings.Join(parts, " "),
		status: "Running",
		cmdObj: cmd,
	}
	mu.Unlock()

	fmt.Printf("[%d] %d\n", id, cmd.Process.Pid)
}

func run(parts []string, stdout, stderr *os.File) {
	if len(parts) == 0 {
		return
	}

	switch parts[0] {
	case "exit":
		os.Exit(0)

	case "cd":
		if len(parts) < 2 {
			return
		}
		path := parts[1]
		if path == "~" {
			path = os.Getenv("HOME")
		}
		os.Chdir(path)

	case "pwd":
		dir, _ := os.Getwd()
		fmt.Fprintln(stdout, dir)

	case "echo":
		fmt.Fprintln(stdout, strings.Join(parts[1:], " "))

	case "type":
		builtins := map[string]bool{
			"echo": true, "exit": true, "pwd": true,
			"cd": true, "type": true, "jobs": true,
		}
		if builtins[parts[1]] {
			fmt.Fprintf(stdout, "%s is a shell builtin\n", parts[1])
		} else {
			path, err := exec.LookPath(parts[1])
			if err != nil {
				fmt.Fprintf(stdout, "%s: not found\n", parts[1])
			} else {
				fmt.Fprintf(stdout, "%s is %s\n", parts[1], path)
			}
		}

	case "jobs":
		checkJobs()
		printJobs()

	default:
		cmd := exec.Command(parts[0], parts[1:]...)
		cmd.Stdout = stdout
		cmd.Stderr = stderr

		err := cmd.Run()
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				stderr.Write(ee.Stderr)
			} else {
				fmt.Fprintf(stderr, "%s: command not found\n", parts[0])
			}
		}
	}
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

		parts := parse(line)
		if len(parts) == 0 {
			continue
		}

		bg := false
		if parts[len(parts)-1] == "&" {
			bg = true
			parts = parts[:len(parts)-1]
		}

		var stdout, stderr *os.File
		stdout = os.Stdout
		stderr = os.Stderr

		for i := 0; i < len(parts); i++ {
			if parts[i] == ">" || parts[i] == "1>" {
				f, _ := os.Create(parts[i+1])
				stdout = f
				parts = append(parts[:i], parts[i+2:]...)
				break
			}
			if parts[i] == ">>" || parts[i] == "1>>" {
				f, _ := os.OpenFile(parts[i+1], os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
				stdout = f
				parts = append(parts[:i], parts[i+2:]...)
				break
			}
			if parts[i] == "2>" {
				f, _ := os.Create(parts[i+1])
				stderr = f
				parts = append(parts[:i], parts[i+2:]...)
				break
			}
			if parts[i] == "2>>" {
				f, _ := os.OpenFile(parts[i+1], os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
				stderr = f
				parts = append(parts[:i], parts[i+2:]...)
				break
			}
		}

		if bg {
			startBackground(parts)
		} else {
			run(parts, stdout, stderr)
		}
	}
}
