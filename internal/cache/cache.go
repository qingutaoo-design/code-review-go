package cache

import (
	"bytes"
	"encoding/gob"
	"time"

	"github.com/coocood/freecache"
)

// LocalCache 本地缓存接口——可替换为其他实现
type LocalCache interface {
	Get(key string) (any, bool)
	Set(key string, value any, ttl time.Duration) bool
	Del(key string)
	Close()
}

// RegisterType 注册将在缓存中使用的类型（gob 序列化需要预先注册）
func RegisterType(value any) {
	gob.Register(value)
}

// freeCache 基于 freecache 的本地缓存实现
type freeCache struct {
	*freecache.Cache
}

// New 创建本地缓存实例
func New(cacheSize int) (LocalCache, error) {
	return &freeCache{Cache: freecache.NewCache(cacheSize)}, nil
}

func (c *freeCache) Get(key string) (any, bool) {
	data, err := c.Cache.Get([]byte(key))
	if err != nil {
		return nil, false
	}
	dec := gob.NewDecoder(bytes.NewReader(data))
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, false
	}
	return value, true
}

func (c *freeCache) Set(key string, value any, ttl time.Duration) bool {
	var buf bytes.Buffer
	enc := gob.NewEncoder(&buf)
	if err := enc.Encode(value); err != nil {
		return false
	}
	ttlSeconds := int(ttl.Seconds())
	if ttlSeconds < 0 {
		ttlSeconds = 0
	}
	return c.Cache.Set([]byte(key), buf.Bytes(), ttlSeconds) == nil
}

func (c *freeCache) Del(key string) {
	c.Cache.Del([]byte(key))
}

func (c *freeCache) Close() {}
