package main

import (
	"fmt"

	"github.com/kuuvahki-labs/sandrone/internal/buildinfo"
)

func main() {
	fmt.Printf("sandrone version %s\n", buildinfo.Summary())
}
