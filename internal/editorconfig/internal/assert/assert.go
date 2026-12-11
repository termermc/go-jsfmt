// Package assert is a test helper. Upstream reports differences with github.com/google/go-cmp;
// this version uses reflect.DeepEqual instead, to avoid the dependency.
package assert

import (
	"reflect"
	"testing"
)

func Equal(t *testing.T, x, y any) {
	t.Helper()

	if !reflect.DeepEqual(x, y) {
		t.Errorf("got %#v, want %#v", y, x)
	}
}

func Nil(t *testing.T, x any) {
	t.Helper()

	Equal(t, x, nil)
}
