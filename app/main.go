package main

import (
"bufio"
"fmt"
"os"
"os/exec"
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

	if command == "pwd" {
		dir, err := os.Getwd()
		if err == nil {
			fmt.Println(dir)
		}
		continue
	}

	if strings.HasPrefix(command, "type ") {
		arg := strings.TrimPrefix(command, "type ")

		switch arg {
		case "echo", "exit", "type", "pwd":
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

	parts := strings.Fields(command)
	if len(parts) == 0 {
		continue
	}

	cmd := exec.Command(parts[0], parts[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		fmt.Printf("%s: command not found\n", parts[0])
	}
}


}
