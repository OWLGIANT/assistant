// Package schedule 提供定时任务的 Cron 表达式解析。
//
// 统一使用 robfig/cron 的标准解析器（分 时 日 月 周，5 段），
// 同时兼容带秒的 6 段表达式。所有时间基于本地时区计算。
package schedule

import (
	"fmt"
	"time"

	"github.com/robfig/cron/v3"
)

// parser 同时支持 5 段（分 时 日 月 周）与 6 段（秒 分 时 日 月 周）表达式。
var parser = cron.NewParser(
	cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.SecondOptional,
)

// Validate 校验 Cron 表达式是否合法。
func Validate(schedule string) error {
	if _, err := parser.Parse(schedule); err != nil {
		return fmt.Errorf("无效的 Cron 表达式 %q: %w", schedule, err)
	}
	return nil
}

// NextRun 计算给定 Cron 表达式在 from 之后的下一次执行时间。
func NextRun(schedule string, from time.Time) (time.Time, error) {
	spec, err := parser.Parse(schedule)
	if err != nil {
		return time.Time{}, fmt.Errorf("无效的 Cron 表达式 %q: %w", schedule, err)
	}
	next := spec.Next(from)
	if next.IsZero() {
		return time.Time{}, fmt.Errorf("Cron 表达式 %q 无后续执行时间", schedule)
	}
	return next, nil
}
