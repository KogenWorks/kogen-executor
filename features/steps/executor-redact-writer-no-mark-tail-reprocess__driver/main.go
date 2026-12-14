//go:build ignore

package main

import (
	"bytes"
	"fmt"
	"os"
)

func main() {
	var sink bytes.Buffer
	w := newRedactWriter(&sink, os.Args[1], os.Args[2])
	for _, chunk := range os.Args[3:] {
		n, err := w.Write([]byte(chunk))
		if n != len(chunk) || err != nil {
			fmt.Fprintf(os.Stderr, "Write(%q) got (%d, %v), want (%d, nil)\n", chunk, n, err, len(chunk))
			os.Exit(1)
		}
	}
	if err := w.Flush(); err != nil {
		fmt.Fprintf(os.Stderr, "Flush got %v, want nil\n", err)
		os.Exit(1)
	}
	if _, err := sink.WriteTo(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
