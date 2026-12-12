package main

import (
	"bufio"
	"context"
	"io"
	"time"
)

// collectFollow reads a live log stream. After the first matching call it
// returns once no further matching call arrives for idle, or when maxWait
// elapses. Cancel ctx to unblock a reader that is still waiting.
func collectFollow(ctx context.Context, r io.Reader, idle, maxWait time.Duration) []ObservedCall {
	lines := make(chan string)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(r)
		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return
			case lines <- scanner.Text():
			}
		}
	}()

	maxTimer := time.NewTimer(maxWait)
	defer maxTimer.Stop()

	var idleTimer *time.Timer
	defer func() {
		if idleTimer != nil {
			idleTimer.Stop()
		}
	}()
	var idleC <-chan time.Time
	var calls []ObservedCall

	for {
		select {
		case <-ctx.Done():
			return calls
		case line, ok := <-lines:
			if !ok {
				return calls
			}
			call, matched := ParseLine(line)
			if !matched {
				continue
			}
			calls = append(calls, call)
			if idleTimer == nil {
				idleTimer = time.NewTimer(idle)
				idleC = idleTimer.C
				continue
			}
			if !idleTimer.Stop() {
				select {
				case <-idleTimer.C:
				default:
				}
			}
			idleTimer.Reset(idle)
		case <-idleC:
			return calls
		case <-maxTimer.C:
			return calls
		}
	}
}
