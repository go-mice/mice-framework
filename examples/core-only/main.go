package main

import (
	"github.com/go-mice/core"
	"github.com/go-mice/examples/core-only/internal/task"
)

func main() {
	core.Run(task.Module())
}
