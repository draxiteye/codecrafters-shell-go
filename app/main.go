package main

import (
"bufio"
"fmt"
"os"
"os/exec"
"strings"
)

func parseCommand(input string) []string {
var args []string
var current strings.Builder


inSingleQuote := false
inDoubleQuote := false

for i := 0; i < len(input); i++ {
	ch := input[i]

	// Backslash handling inside double quotes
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

	// Backslash handling outside quotes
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

func main() {
reader := bufio.NewReader(os.Stdin)


for {
	fmt.Print("$ ")

	command, err := reader.ReadString('\n')
	if err != nil {
		os.Exit(1)
	}

	command = strings.TrimSpace(command)

	if command == "" {
		continue
	}

	parts := parseCommand(command)
	if len(parts) == 0 {
		continue
	}

	// Handle > and 1>
	var redirectFile string

	for i := 0; i < len(parts); i++ {
		if parts[i] == ">" || parts[i] == "1>" {
			if i+1 < len(parts) {
				redirectFile = parts[i+1]
				parts = append(parts[:i], parts[i+2:]...)
			}
			break
		}
	}

	var stdout *os.File = os.Stdout

	if redirectFile != "" {
		file, err := os.Create(redirectFile)
		if err == nil {
			stdout = file
			defer file.Close()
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

		err := os.Chdir(dir)
		if err != nil {
			fmt.Printf("cd: %s: No such file or directory\n", parts[1])
		}

	case "type":
		if len(parts) < 2 {
			continue
		}

		target := parts[1]

		switch target {
		case "echo", "exit", "type", "pwd", "cd":
			fmt.Fprintf(stdout, "%s is a shell builtin\n", target)

		default:
			path, err := exec.LookPath(target)
			if err != nil {
				fmt.Fprintf(stdout, "%s: not found\n", target)
			} else {
				fmt.Fprintf(stdout, "%s is %s\n", target, path)
			}
		}

	default:
		cmd := exec.Command(cmdName, parts[1:]...)
		cmd.Stdout = stdout
		cmd.Stderr = os.Stderr

		err := cmd.Run()
		if err != nil {
			fmt.Printf("%s: command not found\n", cmdName)
		}
	}
}


}
