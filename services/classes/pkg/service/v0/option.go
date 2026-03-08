package svc

import (
	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_classes/pkg/config"
	"github.com/nuTechnologies/opencloud_classes/pkg/reva"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
)

// Option defines a single option function.
type Option func(o *Options)

// Options defines the available options for this package.
type Options struct {
	Logger  zerolog.Logger
	Config  *config.Config
	Store   db.Store
	Storage reva.Storage
}

// newOptions initializes the available default options.
func newOptions(opts ...Option) Options {
	opt := Options{}

	for _, o := range opts {
		o(&opt)
	}

	return opt
}

// Logger provides a function to set the logger option.
func Logger(val zerolog.Logger) Option {
	return func(o *Options) {
		o.Logger = val
	}
}

// Config provides a function to set the config option.
func Config(val *config.Config) Option {
	return func(o *Options) {
		o.Config = val
	}
}

// Store provides a function to set the store option.
func Store(val db.Store) Option {
	return func(o *Options) {
		o.Store = val
	}
}

// Storage provides a function to set the storage option.
func Storage(val reva.Storage) Option {
	return func(o *Options) {
		o.Storage = val
	}
}
