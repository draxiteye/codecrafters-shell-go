package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

type Job struct {
	id            int
	cmd           *exec.Cmd
	commandLine   string
	doneDisplayed bool
}

var backgroundJobs []Job
var nextJobId = 1

func main() {
	scanner := bufio.NewScanner(os.Stdin)

	builtins := map[string]bool{
		"echo": true,
		"exit": true,
		"type": true,
		"pwd":  true,
		"cd":   true,
		"jobs": true,
	}

	for {
		reapCompletedJobs()

		fmt.Print("$ ")
		if !scanner.Scan() {
			return
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		raw := line
		args := parseArgument(line)
		if len(args) == 0 {
			continue
		}

		// redirection
		var outFile, errFile string
		appendOut, appendErr := false, false

		for i := 0; i < len(args); i++ {
			if args[i] == ">>" || args[i] == "1>>" {
				if i+1 < len(args) {
					outFile = args[i+1]
					appendOut = true
					args = append(args[:i], args[i+2:]...)
					i--
				}
			} else if args[i] == ">" || args[i] == "1>" {
				if i+1 < len(args) {
					outFile = args[i+1]
					appendOut = false
					args = append(args[:i], args[i+2:]...)
					i--
				}
			}
		}

		for i := 0; i < len(args); i++ {
			if args[i] == "2>>" {
				if i+1 < len(args) {
					errFile = args[i+1]
					appendErr = true
					args = append(args[:i], args[i+2:]...)
					i--
				}
			} else if args[i] == "2>" {
				if i+1 < len(args) {
					errFile = args[i+1]
					appendErr = false
					args = append(args[:i], args[i+2:]...)
					i--
				}
			}
		}

		cmd := args[0]

		switch cmd {

		case "exit":
			return

		case "echo":
			fmt.Println(strings.Join(args[1:], " "))

		case "pwd":
			dir, _ := os.Getwd()
			fmt.Println(dir)

		case "cd":
			target := ""
			if len(args) > 1 {
				target = args[1]
			}

			if target == "" || target == "~" {
				target = os.Getenv("HOME")
			} else if strings.HasPrefix(target, "/") {
				// absolute
			} else {
				cur, _ := os.Getwd()
				target = filepath.Join(cur, target)
			}

			err := os.Chdir(target)
			if err != nil {
				fmt.Fprintf(os.Stderr, "cd: %s: No such file or directory\n", args[1])
			}

		case "type":
			if len(args) > 1 {
				if builtins[args[1]] {
					fmt.Printf("%s is a shell builtin\n", args[1])
				} else {
					if p := getPath(args[1]); p != "" {
						fmt.Printf("%s is %s\n", args[1], p)
					} else {
						fmt.Printf("%s: not found\n", args[1])
					}
				}
			}

		case "jobs":
			printJobs()

		default:
			execExternal(raw, args, outFile, errFile, appendOut, appendErr)
		}
	}
}

func execExternal(raw string, args []string, outFile, errFile string, appendOut, appendErr bool) {
	background := false

	if len(args) > 1 && args[len(args)-1] == "&" {
		background = true
		args = args[:len(args)-1]
	}

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir, _ = os.Getwd()

	if outFile != "" {
		f := openFile(outFile, appendOut)
		cmd.Stdout = f
	} else {
		cmd.Stdout = os.Stdout
	}

	if errFile != "" {
		f := openFile(errFile, appendErr)
		cmd.Stderr = f
	} else {
		cmd.Stderr = os.Stderr
	}

	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: command not found\n", args[0])
		return
	}

	if background {
		job := Job{
			id:          nextJobId,
			cmd:         cmd,
			commandLine: raw,
		}
		nextJobId++
		backgroundJobs = append(backgroundJobs, job)
		fmt.Printf("[%d] %d\n", job.id, cmd.Process.Pid)
	} else {
		cmd.Wait()
	}
}

func openFile(name string, appendMode bool) *os.File {
	flag := os.O_CREATE | os.O_WRONLY
	if appendMode {
		flag |= os.O_APPEND
	} else {
		flag |= os.O_TRUNC
	}
	f, _ := os.OpenFile(name, flag, 0644)
	return f
}

func getPath(cmd string) string {
	path := os.Getenv("PATH")
	for _, dir := range strings.Split(path, ":") {
		full := filepath.Join(dir, cmd)
		if info, err := os.Stat(full); err == nil && info.Mode()&0111 != 0 {
			return full
		}
	}
	return ""
}

func parseArgument(s string) []string {
	var res []string
	var cur strings.Builder
	inS, inD := false, false

	for i := 0; i < len(s); i++ {
		c := s[i]

		if inS {
			if c == '\'' {
				inS = false
			} else {
				cur.WriteByte(c)
			}
			continue
		}

		if inD {
			if c == '"' {
				inD = false
			} else if c == '\\' && i+1 < len(s) {
				n := s[i+1]
				if n == '"' || n == '\\' || n == '$' || n == '`' {
					cur.WriteByte(n)
					i++
				} else {
					cur.WriteByte(c)
				}
			} else {
				cur.WriteByte(c)
			}
			continue
		}

		if c == '\'' {
			inS = true
		} else if c == '"' {
			inD = true
		} else if c == ' ' {
			if cur.Len() > 0 {
				res = append(res, cur.String())
				cur.Reset()
			}
		} else if c == '\\' && i+1 < len(s) {
			i++
			cur.WriteByte(s[i])
		} else {
			cur.WriteByte(c)
		}
	}

	if cur.Len() > 0 {
		res = append(res, cur.String())
	}

	return res
}

func reapCompletedJobs() {
	i := 0
	for i < len(backgroundJobs) {
		job := backgroundJobs[i]

		if job.cmd.ProcessState != nil {
			i++
			continue
		}

		if job.cmd.Process.Signal(syscall.Signal(0)) != nil {
			fmt.Printf("[%d] Done %s\n", job.id, job.commandLine)
			backgroundJobs = append(backgroundJobs[:i], backgroundJobs[i+1:]...)
		} else {
			i++
		}
	}
}

func printJobs() {
	for i, j := range backgroundJobs {
		status := "Running"
		if j.cmd.ProcessState != nil {
			status = "Done"
		}
		marker := " "
		if i == len(backgroundJobs)-1 {
			marker = "+"
		}
		if i == len(backgroundJobs)-2 {
			marker = "-"
		}
		fmt.Printf("[%d]%s %s %s\n", j.id, marker, status, j.commandLine)
	}
}
