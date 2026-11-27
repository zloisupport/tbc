// Command tbc-gui is the TeraBox desktop file manager. It reads the same
// cookie and base-URL settings (environment or .env) as the tbc CLI.
package main

import (
	"tbc/internal/ui"

	"github.com/joho/godotenv"
)

func main() {
	godotenv.Load()
	ui.Run()
}
