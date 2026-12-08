package platform

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"sevenlink.im/internal/infra/dlock"
	"sevenlink.im/internal/infra/guid"
	"sevenlink.im/internal/infra/wuid"
	"sevenlink.im/pkg/appenv"
	gormx "sevenlink.im/pkg/extension/gorm"
	"sevenlink.im/pkg/i18n"
	"sevenlink.im/pkg/module"
)

type Runtime struct {
	IDs     *guid.Module
	modules *module.Registry
	env     *appenv.Runtime
}

func Open(ctx context.Context, pool *sql.DB) (*Runtime, error) {
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: pool, SkipInitializeWithVersion: true}), &gorm.Config{})
	if err != nil {
		return nil, err
	}
	env := appenv.NewRuntime(appenv.NewIdentity("Mercury", "0.1.0"), appenv.WithDatabase(gormx.NewSharedDatasourceRouter(db)))
	registry := module.NewRegistry()
	runtime := &Runtime{IDs: guid.NewModule(env), env: env, modules: registry}
	if err := registry.Register(i18n.NewModule(env, i18n.Base), dlock.NewModule(env), wuid.NewModule(env), runtime.IDs); err != nil {
		return nil, err
	}
	if err := registry.Activate(); err != nil {
		return nil, err
	}
	if err := registry.Wire(nil); err != nil {
		return nil, err
	}
	if err := registry.Initialize(ctx); err != nil {
		return nil, err
	}
	if err := registry.Start(ctx); err != nil {
		return nil, errors.Join(err, runtime.Close())
	}
	return runtime, nil
}

func (r *Runtime) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(r.modules.Stop(ctx), r.modules.Deinitialize(ctx), r.env.Close())
}
