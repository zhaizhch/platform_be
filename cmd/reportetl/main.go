// package main for running report ETL processes.
package main

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/report/etl"
)

func main() {
	period, err := time.ParseDuration(env.GetEnv("REPORT_ETL_PERIOD"))
	if err != nil {
		period = 30 * time.Second
	}
	tickWithGracefulShutdown(period, etl.All)
}

// Runs the function periodically in a go routine accepting SIGINT/SIGTEM signals for graceful shutdown.
func tickWithGracefulShutdown(period time.Duration, fn func()) {
	shutdown := make(chan int)
	var group sync.WaitGroup
	group.Go(func() {
		ticker := time.NewTicker(period)
		fn()
		for {
			select {
			case <-ticker.C:
				fn()
			case <-shutdown:
				ticker.Stop()
				return
			}
		}
	})
	signaler := make(chan os.Signal, 1)
	signal.Notify(signaler, syscall.SIGINT, syscall.SIGTERM)
	<-signaler
	close(shutdown)
	group.Wait()
}
