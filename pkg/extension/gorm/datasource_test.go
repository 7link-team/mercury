package gormx

import (
	"context"
	"os"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mysqlTestDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("IM_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("IM_TEST_MYSQL_DSN is unset")
	}
	return dsn
}

func TestDatasourceTimezoneConfiguration(t *testing.T) {
	singapore, err := time.LoadLocation("Asia/Singapore")
	require.NoError(t, err)

	mysqlDSN, err := mysqlDSNWithTimezone("user:pass@tcp(localhost:3306)/app?parseTime=false", singapore)
	require.NoError(t, err)
	mysqlConfig, err := mysqldriver.ParseDSN(mysqlDSN)
	require.NoError(t, err)
	assert.True(t, mysqlConfig.ParseTime)
	assert.Equal(t, singapore.String(), mysqlConfig.Loc.String())
	assert.Equal(t, `'Asia/Singapore'`, mysqlConfig.Params["time_zone"])

}

func TestDatasourceTimezoneDefaultsToUTCAndRejectsInvalidName(t *testing.T) {
	location, err := loadLocation("")
	require.NoError(t, err)
	assert.Equal(t, time.UTC, location)

	_, err = (Datasource{
		Type: "mysql", DSN: mysqlTestDSN(t),
		Timezone: "Invalid/Timezone",
	}).Open(t.Context())
	assert.ErrorContains(t, err, "invalid datasource timezone")
}

func TestDatasourceValidation(t *testing.T) {
	_, err := (Datasource{Type: "oracle", DSN: "value"}).Open(t.Context())
	assert.ErrorContains(t, err, "unsupported datasource type")

	_, err = (Datasource{Type: "mysql"}).Open(t.Context())
	assert.ErrorContains(t, err, "DSN is required")

	for _, dialect := range []string{"mysql", " MYSQL "} {
		canonical, err := NormalizeDialect(dialect)
		require.NoError(t, err)
		assert.NotEmpty(t, canonical)
	}
}

func TestDatasourceDriverConfigurationErrors(t *testing.T) {
	_, err := (Datasource{Type: "mysql", DSN: "not-a-dsn"}).Open(t.Context())
	assert.ErrorContains(t, err, "configure mysql timezone")

}

func TestDatasourcePingErrorsCloseConnectionPools(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := (Datasource{
		Type: "mysql",
		DSN:  mysqlTestDSN(t),
	}).Open(canceled)
	assert.ErrorContains(t, err, "ping mysql datasource")

	_, err = (Datasource{
		Type: "mysql",
		DSN:  "user:pass@tcp(127.0.0.1:1)/app?timeout=100ms",
	}).Open(t.Context())
	assert.ErrorContains(t, err, "mysql datasource")

}

func TestDatasourceRouterReadWriteFallbackAndClose(t *testing.T) {
	router, err := NewDatasourceRouter(t.Context(), false, map[string]Datasource{
		"primary": {
			Type:     "mysql",
			DSN:      mysqlTestDSN(t),
			Writable: true,
		},
		"replica": {
			Type:     "mysql",
			DSN:      mysqlTestDSN(t),
			Readable: true,
		},
	})
	require.NoError(t, err)
	assert.True(t, router.HasWriter())
	writer := router.Write()
	reader := router.Read()
	assert.NotNil(t, writer)
	assert.NotNil(t, reader)
	assert.NotSame(t, writer, reader)
	require.NoError(t, router.Close())

	fallback, err := NewDatasourceRouter(t.Context(), false, map[string]Datasource{
		"primary": {
			Type:     "mysql",
			DSN:      mysqlTestDSN(t),
			Writable: true,
		},
	})
	require.NoError(t, err)
	assert.Same(t, fallback.Write(), fallback.Read())
	require.NoError(t, fallback.Close())
	require.NoError(t, fallback.Close())
}

func TestDatasourceRouterKeepsHealthyConnections(t *testing.T) {
	router, err := NewDatasourceRouter(t.Context(), false, map[string]Datasource{
		"broken": {Type: "oracle", DSN: "unused", Writable: true},
		"healthy": {
			Type:     "mysql",
			DSN:      mysqlTestDSN(t),
			Writable: true,
		},
	})
	assert.ErrorContains(t, err, `database "broken"`)
	require.NotNil(t, router.Write())
	require.NoError(t, router.Close())
	assert.NoError(t, (&DatasourceRouter{}).Close())
}

func TestDatasourceRouterRejectsUnusedDatasource(t *testing.T) {
	router, err := NewDatasourceRouter(t.Context(), false, map[string]Datasource{
		"unused": {Type: "mysql", DSN: mysqlTestDSN(t)},
	})
	assert.Nil(t, router)
	assert.ErrorContains(t, err, `datasource "unused" must be readable or writable`)

	empty, err := NewDatasourceRouter(t.Context(), false, nil)
	require.NoError(t, err)
	assert.False(t, empty.HasWriter())
	assert.Nil(t, empty.Write())
	assert.Nil(t, (*DatasourceRouter)(nil).Write())
	assert.Nil(t, (*DatasourceRouter)(nil).Read())
	assert.False(t, (*DatasourceRouter)(nil).HasWriter())
	require.NoError(t, (*DatasourceRouter)(nil).Close())
	require.NoError(t, (&DatasourceRouter{nodes: []*datasourceNode{{name: "nil"}}}).Close())
}

func TestDatasourceRouterNamedHealthAndStats(t *testing.T) {
	router, err := NewDatasourceRouter(t.Context(), false, map[string]Datasource{
		"writer-broken": {Type: "oracle", DSN: "unused", Writable: true},
		"writer-healthy": {
			Type: "mysql", DSN: mysqlTestDSN(t),
			Writable: true, MaxOpenConns: 7,
		},
		"reader": {
			Type: "mysql", DSN: mysqlTestDSN(t),
			Readable: true, MaxOpenConns: 3,
		},
	})
	t.Cleanup(func() { _ = router.Close() })
	require.ErrorContains(t, err, `database "writer-broken"`)

	assert.Equal(t, []string{"reader", "writer-broken", "writer-healthy"}, router.DatasourceNames())
	assert.True(t, router.HasWriter())
	snapshot := router.Probe(t.Context())
	assert.False(t, snapshot.CheckedAt.IsZero())
	assert.NoError(t, snapshot.RoutingError(), "a startup-failed node is not part of the routing set")
	assert.Error(t, snapshot.DatasourceError("writer-broken"))
	assert.ErrorContains(t, snapshot.DatasourceError("missing"), "is not configured")

	stats := router.DatasourceStats()
	require.Len(t, stats, 3)
	assert.Equal(t, "reader", stats[0].Name)
	assert.True(t, stats[0].Up)
	assert.Equal(t, 3, stats[0].Pool.MaxOpenConnections)
	assert.Equal(t, "writer-broken", stats[1].Name)
	assert.False(t, stats[1].Up)
	assert.Equal(t, "writer-healthy", stats[2].Name)
	assert.True(t, stats[2].Up)
	assert.Equal(t, 7, stats[2].Pool.MaxOpenConnections)
}

func TestDatasourceRouterProbeFailsWhenRoutedNodeBecomesUnhealthy(t *testing.T) {
	router, err := NewDatasourceRouter(t.Context(), false, map[string]Datasource{
		"writer-a": {Type: "mysql", DSN: mysqlTestDSN(t), Writable: true},
		"writer-b": {Type: "mysql", DSN: mysqlTestDSN(t), Writable: true},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = router.Close() })

	pool, err := router.nodes[0].db.DB()
	require.NoError(t, err)
	require.NoError(t, pool.Close())
	snapshot := router.Probe(t.Context())
	assert.ErrorContains(t, snapshot.RoutingError(), `routed datasource "writer-a" (writer) is unhealthy`)
	assert.Error(t, snapshot.DatasourceError("writer-a"))
	assert.NoError(t, snapshot.DatasourceError("writer-b"))
}

func TestDatasourceRouterRoundRobinStateIsPerRouter(t *testing.T) {
	newRouter := func() *DatasourceRouter {
		router, err := NewDatasourceRouter(t.Context(), false, map[string]Datasource{
			"a": {Type: "mysql", DSN: mysqlTestDSN(t), Writable: true},
			"b": {Type: "mysql", DSN: mysqlTestDSN(t), Writable: true},
		})
		require.NoError(t, err)
		t.Cleanup(func() { _ = router.Close() })
		return router
	}

	first := newRouter()
	second := newRouter()
	firstA, firstB := first.Write(), first.Write()
	assert.NotSame(t, firstA, firstB)
	assert.Same(t, firstA, first.Write())
	secondA, secondB := second.Write(), second.Write()
	assert.NotSame(t, secondA, secondB)
	assert.Same(t, secondA, second.Write())
}
