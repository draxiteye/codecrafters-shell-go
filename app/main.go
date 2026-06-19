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
		fmt.Fprintln(os.Stderr, "Error reading input:", err)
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

	if strings.HasPrefix(command, "type ") {
		arg := strings.TrimPrefix(command, "type ")

		switch arg {
		case "echo", "exit", "type":
			fmt.Printf("%s is a shell builtin\n", arg)
		default:
			fmt.Printf("%s: not found\n", arg)
		}
		continue
	}

	fmt.Println(command + ": command not found")
}


}
