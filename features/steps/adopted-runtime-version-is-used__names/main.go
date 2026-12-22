//go:build ignore

// Command names uses the exported names of package claudecode from outside it and prints what they
// are for the home given as its argument. The build tag keeps it out of ./... because the names do
// not exist before the change; the step builds this file by its path.
package main

import (
	"encoding/json"
	"os"

	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

func main() {
	home := os.Args[1]
	version, path := claudecode.Active(home)
	words := map[string]string{}
	for _, answer := range os.Args[2:] {
		words[answer] = claudecode.FirstField(answer)
	}
	err := json.NewEncoder(os.Stdout).Encode(map[string]any{
		"ActiveFile": claudecode.ActiveFile, "SourceUpdated": claudecode.SourceUpdated, "SourcePinned": claudecode.SourcePinned,
		"Version": claudecode.Version, "Root": claudecode.Root(home), "RuntimePath": claudecode.RuntimePath(home),
		"active_version": version, "active_path": path, "FirstField": words,
	})
	if err != nil {
		panic(err)
	}
}
