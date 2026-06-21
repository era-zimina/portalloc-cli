package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "portalloc: pass --range and --lease")
	os.Exit(2)
}
