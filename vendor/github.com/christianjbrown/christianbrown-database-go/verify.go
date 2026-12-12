package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"time"
)

const errorConnectionCannotBeVerified = "the database driver's connection cannot be verified before reuse"

// Clock tells the time.
type Clock interface {
	Now() time.Time
}

// SystemClock reads the machine's clock.
type SystemClock struct{}

// Now is the current time.
func (SystemClock) Now() time.Time {
	return time.Now()
}

// PooledConn is everything the MySQL driver's connection offers database/sql. A wrapper has to
// offer all of it, or database/sql falls back to slower paths for whatever is missing.
type PooledConn interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.NamedValueChecker
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

// VerifyingConnector opens connections that are pinged before the pool hands them out again
// after a pause. The driver's own liveness check only sees a connection whose socket has
// already closed. Behind the Cloud SQL socket on Cloud Run the socket can stay open after the
// server has dropped the session, and the query that draws it fails with "invalid connection".
// A ping finds that out first, and database/sql discards the connection and opens another.
type VerifyingConnector struct {
	connector   driver.Connector
	clock       Clock
	verifyAfter time.Duration
}

// NewVerifyingConnector wraps connector. A connection drawn from the pool verifyAfter or longer
// since it was last drawn is pinged first.
func NewVerifyingConnector(connector driver.Connector, clock Clock, verifyAfter time.Duration) *VerifyingConnector {
	return &VerifyingConnector{connector: connector, clock: clock, verifyAfter: verifyAfter}
}

// Connect opens a connection and wraps it.
func (c *VerifyingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.connector.Connect(ctx)
	if err != nil {
		return nil, err
	}

	pooled, ok := conn.(PooledConn)
	if !ok {
		_ = conn.Close() // The connection is never used, so there is nothing to report.

		return nil, errors.New(errorConnectionCannotBeVerified)
	}

	return &verifiedConn{PooledConn: pooled, clock: c.clock, verifyAfter: c.verifyAfter, lastDrawn: c.clock.Now()}, nil
}

// Driver is the wrapped connector's driver.
func (c *VerifyingConnector) Driver() driver.Driver {
	return c.connector.Driver()
}

// verifiedConn is a driver connection that pings before it is reused after a pause.
// database/sql holds a connection's lock while it resets the session, so lastDrawn needs none.
type verifiedConn struct {
	PooledConn
	clock       Clock
	verifyAfter time.Duration
	lastDrawn   time.Time
}

// ResetSession runs as database/sql draws the connection from the pool. Answering
// driver.ErrBadConn makes it close this connection and draw or open another, before any query
// has been sent.
func (c *verifiedConn) ResetSession(ctx context.Context) error {
	if err := c.PooledConn.ResetSession(ctx); err != nil {
		return err
	}

	now := c.clock.Now()
	sinceLastDrawn := now.Sub(c.lastDrawn)
	c.lastDrawn = now
	if sinceLastDrawn < c.verifyAfter {
		return nil
	}

	if err := c.Ping(ctx); err != nil {
		return driver.ErrBadConn
	}

	return nil
}
