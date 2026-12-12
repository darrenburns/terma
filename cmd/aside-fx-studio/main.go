// Command aside-fx-studio opens the code review view of the effects gallery.
package main

import (
	"log"

	t "github.com/darrenburns/terma"
	"github.com/darrenburns/terma/cmd/internal/demos/fxdemo"
)

func main() {
	if err := t.Run(fxdemo.NewReview()); err != nil {
		log.Fatal(err)
	}
}
