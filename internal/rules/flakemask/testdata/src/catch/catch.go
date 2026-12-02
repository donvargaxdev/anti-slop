package catch

import "errors"

func Retry() {
	for {
		if err := errors.New("x"); err == nil {
			break
		}
	}
}
