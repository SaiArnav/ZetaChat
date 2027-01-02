// A small program that updates itself, for the tests.
package main

import (
	"fmt"
	"os"

	"github.com/SaiArnav/ZetaChat/internal/update"
)

var version = "0"

func main() {
	s := update.Store{Path: os.Getenv("APP_STATE")}
	updated, back := s.Begin(version)
	fmt.Printf("version %s updated=%v back=%q args=%q\n", version, updated, back, os.Args[1:])
	if fresh := os.Getenv("APP_FRESH"); fresh != "" && version == "1.0.0" {
		os.Unsetenv("APP_FRESH")
		if err := s.Install(fresh, version, "1.1.0"); err != nil {
			fmt.Println(err)
			os.Exit(3)
		}
		fmt.Println(s.Restart())
		os.Exit(4)
	}
	switch os.Getenv("APP_DO") {
	case "keep":
		s.Keep(version)
	case "crash":
		os.Exit(7)
	case "back":
		if err := s.Back(); err != nil {
			fmt.Println(err)
			os.Exit(5)
		}
		os.Unsetenv("APP_DO")
		fmt.Println(s.Restart())
	}
}
