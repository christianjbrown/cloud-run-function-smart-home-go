package cloudrunfunction

import (
	"math"
	"strconv"
)

// FlagApplier switches a boolean setting on when its variable is exactly "true".
type FlagApplier struct {
	key string
	set func(config *FunctionConfig)
}

// NewFlagApplier returns an applier for the flag variable key.
func NewFlagApplier(key string, set func(config *FunctionConfig)) FlagApplier {
	return FlagApplier{key: key, set: set}
}

// Apply sets the flag when the variable is "true" and leaves the config alone otherwise.
func (a FlagApplier) Apply(config FunctionConfig, env Env) FunctionConfig {
	if env[a.key] != EnvTrue {
		return config
	}

	a.set(&config)

	return config
}

// StringApplier copies a non-empty string variable onto the config.
type StringApplier struct {
	key string
	set func(config *FunctionConfig, value string)
}

// NewStringApplier returns an applier for the string variable key.
func NewStringApplier(key string, set func(config *FunctionConfig, value string)) StringApplier {
	return StringApplier{key: key, set: set}
}

// Apply copies the variable when it is set and not empty.
func (a StringApplier) Apply(config FunctionConfig, env Env) FunctionConfig {
	value := env[a.key]
	if value == "" {
		return config
	}

	a.set(&config, value)

	return config
}

// TTLApplier copies a numeric TTL variable onto the config, truncated to whole seconds.
type TTLApplier struct {
	key       string
	allowZero bool
	set       func(config *FunctionConfig, ttl int)
}

// NewTTLApplier returns an applier for the TTL variable key. When allowZero is false, "0"
// counts as unset; the browser TTL allows it because zero there means "always revalidate".
func NewTTLApplier(key string, allowZero bool, set func(config *FunctionConfig, ttl int)) TTLApplier {
	return TTLApplier{key: key, allowZero: allowZero, set: set}
}

// Apply copies the TTL when the variable holds a finite number.
func (a TTLApplier) Apply(config FunctionConfig, env Env) FunctionConfig {
	value, present := env[a.key]
	if !present {
		return config
	}

	if !a.allowZero && (value == "" || value == envZero) {
		return config
	}

	number, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsInf(number, 0) || math.IsNaN(number) {
		return config
	}

	a.set(&config, int(number))

	return config
}
