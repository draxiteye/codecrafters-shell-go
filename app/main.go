package main

import (
	"bufio"
	"fmt"
	"os"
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

		if command == "exit" {
			break
		}

		if strings.HasPrefix(command, "echo ") {
			fmt.Println(strings.TrimPrefix(command, "echo "))
			continue
		}

		if command == "pwd" {
			dir, _ := os.Getwd()
			fmt.Println(dir)
			continue
		}

		if strings.HasPrefix(command, "type ") {
			arg := strings.TrimPrefix(command, "type ")

			switch arg {
			case "echo", "exit", "type", "pwd":
				fmt.Printf("%s is a shell builtin\n", arg)
			default:
				fmt.Printf("%s: not found\n", arg)
			}
			continue
		}

		fmt.Println(command + ": command not found")
	}
}