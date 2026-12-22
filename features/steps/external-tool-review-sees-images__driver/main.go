package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/KogenAI/kogen-executor/executor"
	"github.com/KogenAI/kogen-executor/executor/antigravity"
	"github.com/KogenAI/kogen-executor/executor/claudecode"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "usage: %s <antigravity|claudecode>\n", os.Args[0])
		os.Exit(2)
	}
	switch os.Args[1] {
	case "antigravity":
		d := antigravity.New().Describe()
		roles := make(map[string]bool, 3)
		for _, r := range []string{executor.RoleShape, executor.RoleBuild, executor.RoleReview} {
			rc, ok := d.RoleCapabilities[r]
			roles[r] = ok && rc.Images
		}
		rc, ok := d.For(executor.RoleReview)
		out := map[string]any{
			"capabilities_images": d.Capabilities.Images,
			"roles":               roles,
			"for_review_ok":       ok,
			"for_review_images":   rc.Images,
		}
		_ = json.NewEncoder(os.Stdout).Encode(out)
	case "claudecode":
		home, err := os.MkdirTemp("", "kogen-cc-desc-*")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer os.RemoveAll(home)
		d := claudecode.New(claudecode.Options{Home: home}).Describe()
		rc, ok := d.For(executor.RoleReview)
		out := map[string]any{
			"capabilities_images": d.Capabilities.Images,
			"for_review_ok":       ok,
			"for_review_images":   rc.Images,
		}
		_ = json.NewEncoder(os.Stdout).Encode(out)
	default:
		fmt.Fprintf(os.Stderr, "unknown executor %q\n", os.Args[1])
		os.Exit(2)
	}
}
