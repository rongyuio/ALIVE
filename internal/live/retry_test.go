package live

import (
	"context"
	"fmt"
	"testing"
)

// 偶发拒绝重试一次；持续拒绝只试一次就放弃；别的错误一次都不重试。
func TestRetryBlocked(t *testing.T) {
	blocked := fmt.Errorf("%w: HTTP 412", ErrBlocked)

	calls := 0
	v, err := RetryBlocked(context.Background(), func(context.Context) (int, error) {
		calls++
		if calls == 1 {
			return 0, blocked
		}
		return 42, nil
	})
	if err != nil || v != 42 || calls != 2 {
		t.Fatalf("偶发拒绝没有救回来：v=%d err=%v calls=%d", v, err, calls)
	}

	calls = 0
	if _, err := RetryBlocked(context.Background(), func(context.Context) (int, error) {
		calls++
		return 0, blocked
	}); err == nil || calls != 2 {
		t.Fatalf("持续拒绝应当只试两次：calls=%d err=%v", calls, err)
	}

	calls = 0
	if _, err := RetryBlocked(context.Background(), func(context.Context) (int, error) {
		calls++
		return 0, context.DeadlineExceeded
	}); err == nil || calls != 1 {
		t.Fatalf("非风控错误不该重试：calls=%d err=%v", calls, err)
	}
}
