package main

import (
	"fmt"
	"slices"
	"strings"
)

func (sh *Shell) Jobs(cmd *Command) error {
	length := len(sh.BackgroundJobs)
	for i, job := range sh.BackgroundJobs {
		cmdString := strings.Join(job.BackgroundProcess.Args, " ")
		marker := " "
		if i == length-2 {
			marker = "-"
		}

		if i == length-1 {
			marker = "+"
		}

		fmt.Fprintf(cmd.Stdout, "[%d]%s  %-24s%s\n", job.ID, marker, job.Status.String(), cmdString)
	}

	sh.BackgroundJobs = slices.DeleteFunc(sh.BackgroundJobs, func(job *Job) bool {
		return job.Status == StatusDone
	})

	return nil
}

