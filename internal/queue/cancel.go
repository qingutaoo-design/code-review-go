package queue

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// CancelKeyPrefix cancel 键前缀，用于标记应跳过的 PR
	CancelKeyPrefix = "cancel:"
)

// SetCancelKey 设置 cancel 键，使指定 PR 的后续处理被跳过
// headSha 用于追踪，上层可凭此检测旧提交是否已被覆盖
func SetCancelKey(ctx context.Context, rdb redis.UniversalClient, repoFullName string, prNumber int, headSha string, ttl time.Duration) error {
	key := BuildCancelKey(repoFullName, prNumber)
	return rdb.Set(ctx, key, headSha, ttl).Err()
}

// RemoveCancelKey 移除 cancel 键（新提交推送或 PR 关闭时调用）
func RemoveCancelKey(ctx context.Context, rdb redis.UniversalClient, repoFullName string, prNumber int) error {
	key := BuildCancelKey(repoFullName, prNumber)
	return rdb.Del(ctx, key).Err()
}

// IsCancelled 检查 cancel 键是否存在
func IsCancelled(ctx context.Context, rdb redis.UniversalClient, repoFullName string, prNumber int) (bool, error) {
	key := BuildCancelKey(repoFullName, prNumber)
	exists, err := rdb.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("check cancel key: %w", err)
	}
	return exists > 0, nil
}

// BuildCancelKey 构造 cancel 键名
func BuildCancelKey(repoFullName string, prNumber int) string {
	return fmt.Sprintf("%s%s:%d", CancelKeyPrefix, repoFullName, prNumber)
}
