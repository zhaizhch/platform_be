package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/viper"
)

// Reader reads configuration from a YAML file.
func Reader(name string) *viper.Viper {
	reader := viper.New()
	paths, _ := filepath.Glob(RootPath(Flags().ConfigPath))
	if i := slices.IndexFunc(paths, func(path string) bool { return strings.HasSuffix(path, name) }); i >= 0 {
		reader.SetConfigFile(paths[i])
	}
	reader.AutomaticEnv()
	reader.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	reader.SetEnvPrefix("CONFIG")
	if err := reader.ReadInConfig(); err != nil {
		panic(err)
	}
	return reader
}

// Read reads configuration from a YAML file as a struct of type T.
func Read[T any](name string, keys ...string) *T {
	reader := Reader(name)
	if key := strings.Join(keys, "."); key != "" {
		reader = reader.Sub(key)
	}
	as := new(T)
	if err := reader.Unmarshal(as); err != nil {
		panic(err)
	}
	return as
}

// RootPath returns the path under the project root directory.
func RootPath(names ...string) string {
	return filepath.Join(root(), filepath.Join(names...))
}

// Path returns the path under the configs directory.
func Path(names ...string) string {
	return RootPath("configs", filepath.Join(names...))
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
