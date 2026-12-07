// command-audit inventories/rechecks command boundaries without starting xggit.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"xggit/internal/commandaudit"
)

func main() {
	root := flag.String("root", ".", "repository root")
	report := flag.String("report", "", "write source inventory JSON")
	policy := flag.String("policy", "internal/commandaudit/reviews.json", "reviewed boundary manifest")
	check := flag.Bool("check", true, "require reviewed source and command routes")
	flag.Parse()
	r, err := commandaudit.Scan(*root)
	if err != nil {
		fail(err)
	}
	if *report != "" {
		b, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(*report, append(b, '\n'), 0644); err != nil {
			fail(err)
		}
	}
	if *check {
		p, err := commandaudit.LoadPolicy(filepath.Join(*root, *policy))
		if err != nil {
			fail(err)
		}
		if issues := commandaudit.Check(r, p); len(issues) > 0 {
			for _, issue := range issues {
				fmt.Fprintln(os.Stderr, issue)
			}
			os.Exit(1)
		}
	}
	fmt.Printf("command boundary inventory: %d functions, %d literal commands; review check=%v\n", len(r.Functions), len(r.Commands), *check)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
