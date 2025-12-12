package helper

import (
	"os"
	"path/filepath"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/config"

	"github.com/spf13/viper"
)

// Configer reads configuration from a YAML file.
func Configer(name string) *viper.Viper {
	configer := viper.New()
	paths, _ := filepath.Glob(config.Flags().ConfigPath)
	// Re-glob using absolute path when the working directory is not the root of the project, e.g. in test.
	if len(paths) == 0 {
		paths, _ = filepath.Glob(filepath.Join(root(), config.Flags().ConfigPath))
	}
	path := Find(paths, func(i int) bool { return strings.HasSuffix(paths[i], name) })
	if path != nil {
		configer.SetConfigFile(*path)
	}
	configer.AutomaticEnv()
	configer.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	configer.SetEnvPrefix("CONFIG")
	if err := configer.ReadInConfig(); err != nil {
		panic(err)
	}
	return configer
}

// Configure reads configuration from a YAML file as a struct of type T.
func Configure[T any](name string, keys ...string) *T {
	configer := Configer(name)
	if key := strings.Join(keys, "."); key != "" {
		configer = configer.Sub(key)
	}
	as := new(T)
	if err := configer.Unmarshal(as); err != nil {
		panic(err)
	}
	return as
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
