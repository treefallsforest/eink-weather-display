//go:build !linux

package power

import (
	"context"
	"time"
)

func WifiDown() {}

func WifiUp(ctx context.Context, timeout time.Duration) error { return nil }

func WaitForWifi(ctx context.Context, timeout time.Duration) error { return nil }

func EnterDeepSleep() error { return nil }
