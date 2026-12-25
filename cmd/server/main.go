// Command server runs yaml-gen Studio on its own. The yaml-gen binary includes the
// same thing as `yaml-gen studio`; this command stays for existing scripts.
package main

import (
	"os"

	"github.com/mrmhthegreat/yaml-gen/pkg/studio"
)

func main() { studio.Main(os.Args[1:], "") }
