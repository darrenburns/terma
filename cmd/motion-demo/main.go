// Command motion-demo opens the release view of the effects gallery.
package main

import (
	"github.com/darrenburns/terma/cmd/internal/demokit"
	"github.com/darrenburns/terma/cmd/internal/demos/fxdemo"
)

func main() { demokit.Run(fxdemo.New()) }
