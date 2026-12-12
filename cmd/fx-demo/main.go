// Command fx-demo previews Terma effects on interactive widgets.
package main

import (
	"github.com/darrenburns/terma/cmd/internal/demokit"
	"github.com/darrenburns/terma/cmd/internal/demos/fxdemo"
)

func main() { demokit.Run(fxdemo.New()) }
