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

	fmt.Println(command + ": command not found")
}


}
