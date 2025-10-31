// package main for running metric ETL processes.
package main

import "gitlab.bjuci.io/platform-be/internal/metric/etl"

func main() {
	etl.All()
}
