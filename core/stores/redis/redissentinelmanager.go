package redis

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"io"
	"runtime"
	"strconv"
	"strings"
	"time"

	red "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/syncx"
)

var (
	sentinelManager = syncx.NewResourceManager()
	// sentinelPoolSize is the default pool size for Sentinel failover clients.
	sentinelPoolSize = 10 * runtime.GOMAXPROCS(0)
)

func getSentinel(r *Redis) (*red.Client, error) {
	cacheKey := sentinelCacheKey(r)
	val, err := sentinelManager.GetResource(cacheKey, func() (io.Closer, error) {
		store := red.NewFailoverClient(newFailoverOptions(r, sentinelPoolSize, idleConns, 0))

		hooks := append([]red.Hook{defaultDurationHook, breakerHook{brk: r.brk}}, r.hooks...)
		for _, hook := range hooks {
			store.AddHook(hook)
		}

		connCollector.registerClient(&statGetter{
			clientType: SentinelType,
			key:        sentinelMetricKey(r),
			poolSize:   sentinelPoolSize,
			poolStats:  store.PoolStats,
		})

		return store, nil
	})
	if err != nil {
		return nil, err
	}

	return val.(*red.Client), nil
}

func newFailoverOptions(r *Redis, poolSize, minIdleConns int, readTimeout time.Duration) *red.FailoverOptions {
	// go-redis v9.21.0 does not support MaintNotificationsConfig on FailoverOptions.
	// Keep the Redis configuration intact so it can be forwarded after upgrading
	// go-redis to a version that exposes the field.
	var tlsConfig *tls.Config
	if r.tls {
		tlsConfig = &tls.Config{InsecureSkipVerify: true}
	}

	return &red.FailoverOptions{
		MasterName:       r.masterName,
		SentinelAddrs:    splitSentinelAddrs(r.Addr),
		Username:         r.User,
		Password:         r.Pass,
		SentinelUsername: r.sentinelUser,
		SentinelPassword: r.sentinelPass,
		DB:               defaultDatabase,
		MaxRetries:       maxRetries,
		PoolSize:         poolSize,
		MinIdleConns:     minIdleConns,
		ReadTimeout:      readTimeout,
		TLSConfig:        tlsConfig,
		Protocol:         r.protocol,
		DisableIdentity:  r.identity,
	}
}

func splitSentinelAddrs(addr string) []string {
	seen := make(map[string]struct{})
	var addrs []string
	for _, each := range strings.Split(addr, addrSep) {
		each = strings.TrimSpace(each)
		if each == "" {
			continue
		}
		if _, ok := seen[each]; ok {
			continue
		}
		seen[each] = struct{}{}
		addrs = append(addrs, each)
	}

	return addrs
}

func sentinelCacheKey(r *Redis) string {
	sentinelAddrs := strings.Join(splitSentinelAddrs(r.Addr), ",")
	digest := sha256.New()
	for _, value := range []string{sentinelAddrs, r.masterName, r.User, r.Pass, r.sentinelUser, r.sentinelPass} {
		_, _ = digest.Write([]byte(value))
		_, _ = digest.Write([]byte{0})
	}
	return strings.Join([]string{SentinelType, sentinelAddrs, r.masterName,
		boolString(r.tls), boolString(r.identity), string(r.maintNotifications), strconv.Itoa(r.protocol),
		hex.EncodeToString(digest.Sum(nil))}, ":")
}

func sentinelMetricKey(r *Redis) string {
	return sentinelCacheKey(r)
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}
