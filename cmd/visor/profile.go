package main

import (
	"os"
	"os/signal"
	"runtime/pprof"
	"sync"
	"syscall"

	"github.com/akrck02/go-renderer/failure"
)

// startProfile records where the processor spends its time until the returned function is called,
// or until Ctrl-C (SIGINT) or SIGTERM ends the visor with the interrupted or terminated code: a
// session started from a terminal, or by a script with a timeout, is usually ended that way, and
// what was measured until then is what the profile is for.
func startProfile(path string) (func(), error) {
	file, err := os.Create(path)
	if err != nil {
		return nil, failure.Wrap(ProfileNotStarted, path, err)
	}
	if err := pprof.StartCPUProfile(file); err != nil {
		file.Close() // the profile's own failure is the one worth reporting
		return nil, failure.Wrap(ProfileNotStarted, path, err)
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt, syscall.SIGTERM)
	stop := sync.OnceFunc(func() {
		signal.Stop(interrupts) // no signal is sent to it after this, so it can be closed
		close(interrupts)
		pprof.StopCPUProfile()
		file.Close() // the profile has its bytes; a close failure cannot be reported on any exit
	})
	go func() {
		if received, interruptedNow := <-interrupts; interruptedNow {
			stop()
			os.Exit(exitCodeOf(received))
		}
	}()
	return stop, nil
}

// exitCodeOf is the exit code of a session a signal ended: terminated for SIGTERM, interrupted
// for Ctrl-C.
func exitCodeOf(received os.Signal) int {
	if received == syscall.SIGTERM {
		return terminated
	}
	return interrupted
}
