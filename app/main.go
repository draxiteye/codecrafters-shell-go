case "jobs":
	mu.Lock()

	i := 0
	for i < len(jobsList) {
		j := &jobsList[i]

		if j.status == "Running" {
			if j.cmd.ProcessState != nil && j.cmd.ProcessState.Exited() {
				j.status = "Done"
			}
		}

		if j.status == "Done" {
			fmt.Printf("[%d]+  Done                    %s\n", j.id, j.command)
			jobsList = append(jobsList[:i], jobsList[i+1:]...)
			continue
		}

		i++
	}

	type item struct {
		job Job
		m   string
	}

	items := make([]item, len(jobsList))

	for i := 0; i < len(jobsList); i++ {
		items[i].job = jobsList[i]
		items[i].m = " "
	}

	for i := 0; i < len(items); i++ {
		for j := i + 1; j < len(items); j++ {
			if items[j].job.id < items[i].job.id {
				items[i], items[j] = items[j], items[i]
			}
		}
	}

	if len(items) > 0 {
		items[len(items)-1].m = "+"
	}
	if len(items) > 1 {
		items[len(items)-2].m = "-"
	}

	for i := 0; i < len(items); i++ {
		j := items[i].job

		cmdStr := j.command
		if j.status == "Running" {
			cmdStr += " &"
		}

		fmt.Printf("[%d]%s  %-24s%s\n",
			j.id,
			items[i].m,
			j.status,
			cmdStr,
		)
	}

	mu.Unlock()