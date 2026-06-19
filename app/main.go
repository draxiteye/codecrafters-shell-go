package main

import (
"bufio"
"fmt"
"os"
"path/filepath"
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
			found := false

			for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
				fullPath := filepath.Join(dir, arg)

				info, err := os.Stat(fullPath)
				if err == nil && !info.IsDir() && info.Mode()&0111 != 0 {
					fmt.Printf("%s is %s\n", arg, fullPath)
					found = true
					break
				}
			}

			if !found {
				fmt.Printf("%s: not found\n", arg)
			}
		}
		continue
	}

	fmt.Println(command + ": command not found")
}


}
