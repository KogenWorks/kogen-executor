package main

import (
	"os"

	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

func main() {
	os.Exit(claudecode.RunHook(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
