package main

import (
	"log"
	"os"
	"xggit/internal/app"
	"xggit/internal/appexec"
	"xggit/internal/buildinfo"
	"xggit/internal/selfupdate"
)

func main() {
	if handled, err := selfupdate.RecoveryCLI(os.Args[1:], buildinfo.Identifier); handled {
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	paths, err := appexec.ReceiveUpdateRelaunch(os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if err := app.Run(paths); err != nil {
		log.Fatal(err)
	}
}
