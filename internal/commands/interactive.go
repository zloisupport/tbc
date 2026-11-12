package commands

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v3"
)

const replCmdName = "repl"

var replCmd = &cli.Command{
	Name:                   replCmdName,
	Usage:                  "Start interactive REPL mode",
	UsageText:              fmt.Sprintf("%s %s", CliName, replCmdName),
	Flags:                  []cli.Flag{},
	UseShortOptionHandling: true,
}

func init() {
	replCmd.Action = func(ctx context.Context, cmd *cli.Command) error {
		return RunInteractive()
	}
}

func RunInteractive() error {
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print("tbc> ")

	// Customize CommandNotFound for interactive mode
	originalHandler := app.CommandNotFound
	app.CommandNotFound = func(ctx context.Context, c *cli.Command, s string) {
		fmt.Fprintf(os.Stderr, "Command not found: %s\n", s)
	}
	defer func() { app.CommandNotFound = originalHandler }()

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			fmt.Print("tbc> ")
			continue
		}

		if line == "exit" || line == "quit" {
			break
		}

		// Split the line into arguments, honoring single and double quotes so
		// names with spaces work (e.g. get "Я сервер.docx").
		args, err := splitArgs(line)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			fmt.Print("tbc> ")
			continue
		}
		if len(args) == 0 {
			fmt.Print("tbc> ")
			continue
		}

		// Prepend program name to args to satisfy urfave/cli requirements
		// app.Run expects [program_name, command, subcommands...]
		cmdArgs := append([]string{"tbc"}, args...)

		// Execute the command
		// We need to handle panics or exits if urfave/cli tries to exit
		// But urfave/cli v3 usually returns error instead of exiting unless configured otherwise
		err = app.Run(context.Background(), cmdArgs)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
		}

		fmt.Print("tbc> ")
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading standard input: %w", err)
	}

	return nil
}

// splitArgs splits an interactive command line into arguments. Single and
// double quotes group words, so file names containing spaces do not need to
// be escaped. Backslashes are kept as-is (Windows paths), and an unterminated
// quote returns an error instead of silently mis-parsing the line.
func splitArgs(line string) ([]string, error) {
	var (
		args    []string
		b       strings.Builder
		quote   rune
		started bool
	)

	flush := func() {
		if started {
			args = append(args, b.String())
			b.Reset()
			started = false
		}
	}

	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			started = true
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			flush()
		default:
			b.WriteRune(r)
			started = true
		}
	}

	if quote != 0 {
		return nil, fmt.Errorf("unclosed %c quote", quote)
	}
	flush()
	return args, nil
}
