package main

import (
	"github.com/ichinya/lekalo-go/internal/wire"
	"github.com/ichinya/lekalo-go/runtime"
)

func main() { wire.Run(runtime.Handle, 2) }
