package cmdutil

import (
	"reflect"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

var Open = app.Open

var defaultOpenPtr = reflect.ValueOf(app.Open).Pointer()

// OpenReadOnly skips Guard KnownFolder resolution when Open has not been
// overridden by a test fixture.
func OpenReadOnly() (*lifecycle.Service, error) {
	if Open != nil && reflect.ValueOf(Open).Pointer() != defaultOpenPtr {
		return Open()
	}
	return app.OpenReadOnly()
}

func Engine() (*auto.Engine, error) {
	svc, err := Open()
	if err != nil {
		return nil, err
	}
	return app.Engine(svc), nil
}
