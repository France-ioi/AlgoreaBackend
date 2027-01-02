package database

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTruncatePropagationSourceID(t *testing.T) {
	assert.Equal(t, "short", truncatePropagationSourceID("short"))
	long := strings.Repeat("a", 300)
	assert.Equal(t, strings.Repeat("a", 255), truncatePropagationSourceID(long))
}
