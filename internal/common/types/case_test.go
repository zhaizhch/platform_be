package types

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCamel2Snake(t *testing.T) {
	req := require.New(t)
	tests := []struct {
		input map[string]string
	}{
		{
			input: map[string]string{
				"cpuCores":    "cpu_cores",
				"CpuCores":    "cpu_cores",
				"CPUCores":    "cpu_cores",
				"memGib":      "mem_gib",
				"MEMGib":      "mem_gib",
				"mySQL":       "my_sql",
				"MySQL":       "my_sql",
				"mySql":       "my_sql",
				"createdTime": "created_time",
				"CreatedTime": "created_time",
			},
		},
	}

	for _, test := range tests {
		for key, val := range test.input {
			output := ToSnake(key)
			req.EqualValues(val, output)
		}
	}
}
