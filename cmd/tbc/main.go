package main

import (
	"fmt"
	"os"
	"tbc/internal/commands"
	"tbc/internal/ui"

	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load()

	if len(os.Args) < 2 || os.Args[1] == "gui" || os.Args[1] == "--gui" {
		ui.Run()
		return
	}

	if os.Args[1] == "repl" {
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
