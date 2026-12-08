// Command dbgen generates dlock's typed query package. It is invoked by the
// generate directive in the dlock package, so it inherits that package's
// directory as its working directory.
package main

import (
	"sevenlink.im/internal/infra/dlock/model"
	gengorm "sevenlink.im/pkg/extension/gorm/gen"
)

func main() { gengorm.Generate(model.LockRow{}) }
