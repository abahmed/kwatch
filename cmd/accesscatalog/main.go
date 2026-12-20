package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/abahmed/kwatch/internal/accesscatalog"
)

func main() {
	output := flag.String("output", "", "path to the access file to write")
	flag.Parse()
	if *output == "" {
		fmt.Fprintln(os.Stderr, "-output is required")
		os.Exit(2)
	}
	content := accesscatalog.Render()
	if err := os.WriteFile(*output, []byte(content), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
