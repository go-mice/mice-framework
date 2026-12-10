package main

import (
	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/examples/core-only/internal/task"
)

func main() {
	core.Run(task.Module())
}
