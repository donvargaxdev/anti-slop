package leave

import "time"

func Wait(deadline time.Time) {
	for time.Now().Before(deadline) {
	}
	for {
		select {
		case <-time.After(time.Second):
			return
		}
	}
}
