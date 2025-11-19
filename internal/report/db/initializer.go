// Package db for database stuffs.
package db

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gitlab.bjuci.io/platform-be/internal/common/components"
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/report/helper"

	"github.com/spf13/viper"
	"gorm.io/gorm"
)

var primaryDb, reportDb *gorm.DB

var once1, once2 sync.Once

// Primary database as singleton.
func Primary() *gorm.DB {
	if primaryDb == nil {
		once1.Do(func() {
			primaryDb = initialize(&read[_PrimaryConfig]("pgsql-client.yaml").Db.Master)
		})
	}
	return primaryDb
}

// Report database as singleton.
func Report() *gorm.DB {
	if reportDb == nil {
		once2.Do(func() {
			reportDb = initialize(&read[_ReportConfig]("reportdb.yaml").Reportdb.Master)
		})
	}
	return reportDb
}

func initialize(dbConfig *config.DBConfig) *gorm.DB {
	db, err := components.InitDB(dbConfig)
	if err != nil {
		panic(err)
	}
	return db
}

type _PrimaryConfig struct {
	Db struct {
		Master config.DBConfig
	}
}

type _ReportConfig struct {
	Reportdb struct {
		Master config.DBConfig
	}
}

func read[T _PrimaryConfig | _ReportConfig](filename string) *T {
	viperNew := viper.New()
	paths, _ := filepath.Glob(config.Flags().ConfigPath)
	// Re-glob using absolute path when the working directory is not the root of the project, e.g. in test.
	if len(paths) == 0 {
		paths, _ = filepath.Glob(filepath.Join(root(), config.Flags().ConfigPath))
	}
	path := helper.Find(paths, func(i int) bool { return filepath.Base(paths[i]) == filename })
	if path != nil {
		viperNew.SetConfigFile(*path)
	}
	viperNew.AutomaticEnv()
	viperNew.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viperNew.SetEnvPrefix("CONFIG")
	if err := viperNew.ReadInConfig(); err != nil {
		panic(err)
	}
	newConfig := new(T)
	if err := viperNew.Unmarshal(newConfig); err != nil {
		panic(err)
	}
	return newConfig
}

func root() string {
	dir, _ := os.Getwd()
	for {
		if files, _ := filepath.Glob(filepath.Join(dir, "configs")); len(files) > 0 {
			return dir
		}
		if parent := filepath.Dir(dir); parent != dir {
			dir = parent
		} else {
			break
		}
	}
	return ""
}
