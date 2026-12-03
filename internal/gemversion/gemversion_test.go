package gemversion

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func cmp(t *testing.T, a, b string) int {
	t.Helper()
	va, err := New(a)
	assert.NoError(t, err)
	vb, err := New(b)
	assert.NoError(t, err)
	return va.Compare(vb)
}

func TestCompare(t *testing.T) {
	assert.Equal(t, 0, cmp(t, "1.0", "1"))
	assert.Equal(t, 0, cmp(t, "1.0.0", "1"))
	assert.Equal(t, 1, cmp(t, "1.10", "1.9"))
	assert.Equal(t, -1, cmp(t, "1.0.a", "1.0"))
	assert.Equal(t, -1, cmp(t, "1.0-rc1", "1.0"))
	assert.Equal(t, 1, cmp(t, "1.0.b", "1.0.a"))
	assert.Equal(t, 1, cmp(t, "2", "1.99999"))
	assert.Equal(t, 1, cmp(t, "1.0.0.1", "1"))
}

func TestMalformed(t *testing.T) {
	_, err := New("1..2")
	assert.Error(t, err)
	_, err = New("abc")
	assert.Error(t, err)
	assert.True(t, Correct("1.2.3"))
}
