package database

import "time"

// ConnectionPool is the part of *sql.DB that PoolSettings tunes.
type ConnectionPool interface {
	SetConnMaxIdleTime(d time.Duration)
	SetConnMaxLifetime(d time.Duration)
}

// PoolSettings bounds how long the pool keeps a connection. A connection the network or the
// server has quietly dropped stays in an unbounded pool until a request draws it and fails, so
// both should be positive and shorter than anything between here and MySQL that drops idle
// connections. These are configuration: the caller reads them from its own settings.
type PoolSettings struct {
	// MaxIdleTime closes a connection that has sat unused for this long.
	MaxIdleTime time.Duration
	// MaxLifetime closes a connection this long after it opened, however busy it is.
	MaxLifetime time.Duration
}

// ApplyTo sets both limits on the pool.
func (s PoolSettings) ApplyTo(pool ConnectionPool) {
	pool.SetConnMaxIdleTime(s.MaxIdleTime)
	pool.SetConnMaxLifetime(s.MaxLifetime)
}
