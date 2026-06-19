package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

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

		parts := strings.Fields(command)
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

			err := os.Chdir(dir)
			if err != nil {
				fmt.Printf("cd: %s: No such file or directory\n", dir)
			}

		case "type":
			if len(parts) < 2 {
				continue
			}

			target := parts[1]

			switch target {
			case "echo", "exit", "type", "pwd", "cd":
				fmt.Printf("%s is a shell builtin\n", target)

			default:
				path, err := exec.LookPath(target)
				if err != nil {
					fmt.Printf("%s: not found\n", target)
				} else {
					fmt.Printf("%s is %s\n", target, path)
				}
			}

		default:
			cmd := exec.Command(cmdName, parts[1:]...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stdout

			err := cmd.Run()
			if err != nil {
				fmt.Printf("%s: command not found\n", cmdName)
			}
		}
	}
}