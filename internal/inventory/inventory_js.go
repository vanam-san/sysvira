package inventory

import (
	"context"
	"errors"

	"github.com/vanam-san/sysvira/internal/domain"
)

// A web page can't read the computer. The web demo always uses sample data.

func startup(context.Context) ([]Item, domain.Status) {
	return nil, domain.StatusOf(errors.ErrUnsupported, "startup items")
}

func services(context.Context) ([]Item, domain.Status) {
	return nil, domain.StatusOf(errors.ErrUnsupported, "services")
}

func tasks(context.Context) ([]Item, domain.Status) {
	return nil, domain.StatusOf(errors.ErrUnsupported, "scheduled tasks")
}
