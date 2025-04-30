package types

import (
	"github.com/iancoleman/strcase"
)

func init() {
	// results in "Api" using ToCamel("API")
	// results in "api" using ToLowerCamel("API")
	strcase.ConfigureAcronym("API", "api")
	// results in "PostgreSQL" using ToCamel("PostgreSQL")
	// results in "postgreSQL" using ToLowerCamel("PostgreSQL")
	strcase.ConfigureAcronym("PostgreSQL", "postgreSQL")
	strcase.ConfigureAcronym("MySQL", "mysql")
}

// ToSnake convert camelCase/PascalCase to snake case
func ToSnake(input string) string {
	return strcase.ToSnake(input)
}
