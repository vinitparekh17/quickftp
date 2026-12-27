package main

import "os/exec"

// Explorer returns a failure code even when it opens the folder, so only a failure
// to start it is an error.
func openFolder(dir string) error {
	cmd := exec.Command("explorer.exe", dir)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
