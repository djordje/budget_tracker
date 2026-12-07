package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCommandDispatch(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	for _, args := range [][]string{nil, {"serve"}, {"migrate", "up"}, {"migrate", "status"}} {
		var stderr bytes.Buffer
		assert.Equal(t, 1, run(args, &stderr), "valid command requires configuration: %v", args)
	}
	for _, args := range [][]string{{"unknown"}, {"serve", "extra"}, {"migrate"}, {"migrate", "down"}, {"migrate", "up", "extra"}} {
		var stderr bytes.Buffer
		assert.Equal(t, 2, run(args, &stderr), "%v", args)
		assert.Contains(t, stderr.String(), "usage:")
	}
}
