package leave

import (
	"errors"
	"testing"
)

func Retry(t *testing.T) {
	for {
		if err := errors.New("x"); err == nil {
			break
		}
	}
	if err := errors.New("x"); err != nil {
		t.Skip("not a test file")
	}
}
