package realtime

import (
	"slices"
	"testing"
)

func TestRedisOptions(t *testing.T) {
	cluster, err := redisOptions("redis+cluster://user:secret@127.0.0.1:17300?addr=127.0.0.1:17301&addr=127.0.0.1:17302")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cluster.InitAddress, []string{"127.0.0.1:17300", "127.0.0.1:17301", "127.0.0.1:17302"}) ||
		cluster.Username != "user" || cluster.Password != "secret" || cluster.TLSConfig != nil {
		t.Fatalf("cluster options %+v", cluster)
	}
	plain, err := redisOptions("127.0.0.1:6379")
	if err != nil || !slices.Equal(plain.InitAddress, []string{"127.0.0.1:6379"}) {
		t.Fatalf("host:port %+v %v", plain, err)
	}
	secure, err := redisOptions("rediss://cache:6380/2?force_resp2=true")
	if err != nil || secure.TLSConfig == nil || secure.SelectDB != 2 || !secure.AlwaysRESP2 {
		t.Fatalf("rediss %+v %v", secure, err)
	}
	sentinel, err := redisOptions("redis+sentinel://s1:26379?sentinel_master_name=main&addr=s2:26379&sentinel_password=p")
	if err != nil || sentinel.Sentinel.MasterSet != "main" || sentinel.Sentinel.Password != "p" || len(sentinel.InitAddress) != 2 {
		t.Fatalf("sentinel %+v %v", sentinel, err)
	}
	tls, err := redisOptions("redis://cache:6379?tls_enabled=true")
	if err != nil || tls.TLSConfig == nil {
		t.Fatalf("tls_enabled %+v %v", tls, err)
	}
	for _, bad := range []string{"redis+sentinel://s1:26379", "http://cache:6379", "redis+mesh://cache:6379", "redis://cache:6379/x",
		"redis://cache:6379?tls_enabled=maybe", "tcp+cluster://cache:6379", "redis://"} {
		if _, err := redisOptions(bad); err == nil {
			t.Errorf("%s was accepted", bad)
		}
	}
}
