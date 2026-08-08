package redis

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9/maintnotifications"
	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/core/syncx"
)

func TestSplitSentinelAddrs(t *testing.T) {
	assert.Equal(t, []string{"sentinel-1:26379", "sentinel-2:26379"},
		splitSentinelAddrs(" sentinel-1:26379, sentinel-2:26379 , sentinel-1:26379 "))
	assert.Equal(t, []string{"rfs-redis.dev1-infra.svc.cluster.local:26379"},
		splitSentinelAddrs("rfs-redis.dev1-infra.svc.cluster.local:26379"))
}

func TestNewFailoverOptions(t *testing.T) {
	r := newRedis(" sentinel-1:26379, sentinel-2:26379 ", Sentinel("mymaster"),
		WithUser("redis-user"), WithPass("redis-password"), WithSentinelUser("sentinel-user"),
		WithSentinelPass("sentinel-password"), WithTLS(), WithProtocol(2), WithIdentity())
	r.maintNotifications = maintnotifications.ModeAuto

	options := newFailoverOptions(r, 7, 3, time.Second)
	assert.Equal(t, "mymaster", options.MasterName)
	assert.Equal(t, []string{"sentinel-1:26379", "sentinel-2:26379"}, options.SentinelAddrs)
	assert.Equal(t, "redis-user", options.Username)
	assert.Equal(t, "redis-password", options.Password)
	assert.Equal(t, "sentinel-user", options.SentinelUsername)
	assert.Equal(t, "sentinel-password", options.SentinelPassword)
	assert.Equal(t, defaultDatabase, options.DB)
	assert.Equal(t, maxRetries, options.MaxRetries)
	assert.Equal(t, 7, options.PoolSize)
	assert.Equal(t, 3, options.MinIdleConns)
	assert.Equal(t, time.Second, options.ReadTimeout)
	assert.NotNil(t, options.TLSConfig)
	assert.Equal(t, 2, options.Protocol)
	assert.True(t, options.DisableIdentity)

	// go-redis v9.21.0 does not expose MaintNotificationsConfig on FailoverOptions.
	// Keep this assertion on Redis so a future go-redis upgrade can add forwarding safely.
	assert.Equal(t, maintnotifications.ModeAuto, r.maintNotifications)
}

func TestNewRedisWithSentinelConf(t *testing.T) {
	conf := RedisConf{
		Host:               "sentinel.example:26379",
		Type:               SentinelType,
		MasterName:         "mymaster",
		User:               "redis-user",
		Pass:               "redis-password",
		SentinelUser:       "sentinel-user",
		SentinelPass:       "sentinel-password",
		Tls:                true,
		Protocol:           2,
		DisableIdentity:    true,
		MaintNotifications: string(maintnotifications.ModeAuto),
		NonBlock:           true,
	}

	r, err := NewRedis(conf)
	if assert.NoError(t, err) {
		assert.Equal(t, SentinelType, r.Type)
		assert.Equal(t, conf.MasterName, r.masterName)
		assert.Equal(t, conf.SentinelUser, r.sentinelUser)
		assert.Equal(t, conf.SentinelPass, r.sentinelPass)
		assert.True(t, r.tls)
		assert.Equal(t, 2, r.protocol)
		assert.True(t, r.identity)
		assert.Equal(t, maintnotifications.ModeAuto, r.maintNotifications)
	}
	assert.Equal(t, SentinelType, conf.NewRedis().Type)
}

func TestSentinelCacheKeyIncludesConnectionConfigurationWithoutLeakingCredentials(t *testing.T) {
	base := newRedis("sentinel.example:26379", Sentinel("master-a"), WithUser("redis-user"),
		WithPass("redis-password"), WithSentinelUser("sentinel-user"), WithSentinelPass("sentinel-password"),
		WithTLS(), WithProtocol(2))
	baseKey := sentinelCacheKey(base)

	variants := []*Redis{
		newRedis(base.Addr, Sentinel("master-b"), WithUser(base.User), WithPass(base.Pass),
			WithSentinelUser(base.sentinelUser), WithSentinelPass(base.sentinelPass), WithTLS(), WithProtocol(2)),
		newRedis(base.Addr, Sentinel(base.masterName), WithUser("another-user"), WithPass(base.Pass),
			WithSentinelUser(base.sentinelUser), WithSentinelPass(base.sentinelPass), WithTLS(), WithProtocol(2)),
		newRedis(base.Addr, Sentinel(base.masterName), WithUser(base.User), WithPass("another-password"),
			WithSentinelUser(base.sentinelUser), WithSentinelPass(base.sentinelPass), WithTLS(), WithProtocol(2)),
		newRedis(base.Addr, Sentinel(base.masterName), WithUser(base.User), WithPass(base.Pass),
			WithSentinelUser("another-sentinel-user"), WithSentinelPass(base.sentinelPass), WithTLS(), WithProtocol(2)),
		newRedis(base.Addr, Sentinel(base.masterName), WithUser(base.User), WithPass(base.Pass),
			WithSentinelUser(base.sentinelUser), WithSentinelPass("another-sentinel-password"), WithTLS(), WithProtocol(2)),
		newRedis(base.Addr, Sentinel(base.masterName), WithUser(base.User), WithPass(base.Pass),
			WithSentinelUser(base.sentinelUser), WithSentinelPass(base.sentinelPass), WithProtocol(2)),
		newRedis(base.Addr, Sentinel(base.masterName), WithUser(base.User), WithPass(base.Pass),
			WithSentinelUser(base.sentinelUser), WithSentinelPass(base.sentinelPass), WithTLS(), WithProtocol(3)),
	}
	for _, variant := range variants {
		assert.NotEqual(t, baseKey, sentinelCacheKey(variant))
	}
	assert.NotContains(t, baseKey, "redis-password")
	assert.NotContains(t, baseKey, "sentinel-password")
}

func TestGetSentinelInstallsHooksAndDoesNotReuseCredentials(t *testing.T) {
	sentinelManager = syncx.NewResourceManager()
	t.Cleanup(func() { _ = sentinelManager.Close() })

	r1 := newRedis("sentinel.example:26379", Sentinel("master-a"), WithPass("redis-password"),
		WithSentinelPass("sentinel-password"), WithHook(myHook{includePing: true}))
	r2 := newRedis("sentinel.example:26379", Sentinel("master-b"), WithPass("redis-password"))
	r3 := newRedis("sentinel.example:26379", Sentinel("master-a"), WithPass("another-password"))

	c1, err := getSentinel(r1)
	assert.NoError(t, err)
	c2, err := getSentinel(r2)
	assert.NoError(t, err)
	c3, err := getSentinel(r3)
	assert.NoError(t, err)
	assert.NotSame(t, c1, c2)
	assert.NotSame(t, c1, c3)

	err = c1.Ping(context.Background()).Err()
	assert.EqualError(t, err, "durationHook error")
	assert.NotContains(t, sentinelCacheKey(r1), "redis-password")
	assert.NotContains(t, sentinelCacheKey(r1), "sentinel-password")
	assert.NotContains(t, sentinelMetricKey(r1), "redis-password")
	assert.NotContains(t, sentinelMetricKey(r1), "sentinel-password")
}

func TestCreateBlockingNodeForSentinel(t *testing.T) {
	r := newRedis("sentinel.example:26379", Sentinel("mymaster"), WithUser("redis-user"),
		WithPass("redis-password"), WithSentinelUser("sentinel-user"), WithSentinelPass("sentinel-password"),
		WithTLS(), WithProtocol(2), WithIdentity(), WithHook(myHook{includePing: true}))
	node, err := CreateBlockingNode(r)
	if assert.NoError(t, err) {
		defer node.Close()
		bridge, ok := node.(*clientBridge)
		if assert.True(t, ok) {
			assert.Equal(t, 1, bridge.Options().PoolSize)
			assert.Equal(t, 1, bridge.Options().MinIdleConns)
			assert.Equal(t, "redis-user", bridge.Options().Username)
			assert.Equal(t, "redis-password", bridge.Options().Password)
			assert.NotNil(t, bridge.Options().TLSConfig)
			assert.Equal(t, 2, bridge.Options().Protocol)
			assert.True(t, bridge.Options().DisableIdentity)
			assert.EqualError(t, bridge.Ping(context.Background()).Err(), "durationHook error")
		}
	}
}
