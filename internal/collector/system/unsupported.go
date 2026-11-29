//go:build !linux

package system

import (
	"context"
	"github.com/DELMEERs/hattical/internal/collector"
)

type Collector struct{ Proc string }

func (c Collector) Name() string { return "linux-system" }
func (c Collector) Collect(context.Context) collector.Result {
	b := collector.New(c.Name())
	b.Warn("unsupported", "system collector requires Linux")
	return b.Result()
}
