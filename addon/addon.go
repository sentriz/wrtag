package addon

import (
	"context"
	"errors"
	"fmt"
)

type Addon interface {
	Check() error
	ProcessRelease(ctx context.Context, cover string, paths []string) error
}

var registry = map[string]func(conf string) (Addon, error){}

func Register[A Addon](name string, addn func(conf string) (A, error)) {
	if _, ok := registry[name]; ok {
		panic(fmt.Errorf("addon %q already registered", name))
	}
	registry[name] = func(conf string) (Addon, error) {
		return addn(conf)
	}
}

func New(name, conf string) (Addon, error) {
	newAddon, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("addon %q not found", name)
	}
	return newAddon(conf)
}

// Flusher is an optional interface implemented by addons that defer work until
// a batch of releases has been imported.
type Flusher interface {
	Flush(ctx context.Context) error
}

// FlushAll runs Flush on each addon that implements Flusher.
func FlushAll(ctx context.Context, addons []Addon) error {
	var errs []error
	for _, addn := range addons {
		flusher, ok := addn.(Flusher)
		if !ok {
			continue
		}
		if err := flusher.Flush(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
