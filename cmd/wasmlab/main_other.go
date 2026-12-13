//go:build !(js && wasm)

package main

import (
	"fmt"
	"io"
	"os"
)

// Outside the browser: go run ./cmd/wasmlab <experiment> < input.txt
func main() {
	if len(os.Args) != 2 {
		for _, e := range Experiments() {
			fmt.Println(e.Name)
		}
		return
	}
	in, err := io.ReadAll(io.LimitReader(os.Stdin, maxInput+1))
	if err == nil {
		var out string
		if out, err = Run(os.Args[1], string(in)); err == nil {
			fmt.Println(out)
			return
		}
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
