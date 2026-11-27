// Command tbc is the TeraBox command-line client. It does not link the GUI,
// so it builds without cgo; the window is the separate tbc-gui program.
package main

import (
	"fmt"
	"os"
	"tbc/internal/commands"

	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load()

	if len(os.Args) > 1 && (os.Args[1] == "gui" || os.Args[1] == "--gui") {
		fmt.Fprintln(os.Stderr, "tbc: the GUI is a separate program, run tbc-gui")
		os.Exit(2)
	}

	if len(os.Args) > 1 && os.Args[1] == "repl" {
		if err := commands.RunInteractive(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	if err := commands.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
