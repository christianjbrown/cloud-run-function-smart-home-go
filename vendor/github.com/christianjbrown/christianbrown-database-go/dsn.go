package database

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/go-sql-driver/mysql"
)

const (
	doctrineSchemeMySQL    = "mysql"
	doctrineUnixSocketKey  = "unix_socket"
	defaultMySQLPort       = "3306"
	networkTCP             = "tcp"
	networkUnix            = "unix"
	pathSeparator          = "/"
	errorDSNFormat         = "parsing the database DSN: %w"
	errorDSNSchemeFormat   = "the database DSN scheme is %q, not mysql"
	errorDSNMissingDBName  = "the database DSN names no schema"
	errorDSNMissingAddress = "the database DSN has neither a host nor a unix_socket"
)

// DSNConverter turns the Doctrine-style URL the PHP functions use into a Go MySQL config, so
// both read the same secret.
type DSNConverter interface {
	Convert(dsn string) (*mysql.Config, error)
}

// DoctrineDSNConverter reads mysql://user:password@host[:port]/schema[?unix_socket=/path].
// A unix_socket wins over the host, as it does for PDO. Other query parameters, Doctrine's
// driver among them, mean nothing to the Go driver and are ignored.
type DoctrineDSNConverter struct{}

// Convert parses the URL.
func (DoctrineDSNConverter) Convert(dsn string) (*mysql.Config, error) {
	parsed, err := url.Parse(dsn)
	if err != nil {
		return nil, fmt.Errorf(errorDSNFormat, err)
	}

	if parsed.Scheme != doctrineSchemeMySQL {
		return nil, fmt.Errorf(errorDSNSchemeFormat, parsed.Scheme)
	}

	config := mysql.NewConfig()
	config.User = parsed.User.Username()
	config.Passwd, _ = parsed.User.Password()
	config.DBName = strings.TrimPrefix(parsed.Path, pathSeparator)
	if config.DBName == "" {
		return nil, errors.New(errorDSNMissingDBName)
	}

	if socket := parsed.Query().Get(doctrineUnixSocketKey); socket != "" {
		config.Net = networkUnix
		config.Addr = socket

		return config, nil
	}

	if parsed.Hostname() == "" {
		return nil, errors.New(errorDSNMissingAddress)
	}

	port := parsed.Port()
	if port == "" {
		port = defaultMySQLPort
	}

	config.Net = networkTCP
	config.Addr = net.JoinHostPort(parsed.Hostname(), port)

	return config, nil
}

// OpenDoctrineDSN converts the DSN and opens a pool over it, bounded by pool, whose connections
// are verified before reuse after a pause. Nothing connects until the first query.
func OpenDoctrineDSN(converter DSNConverter, dsn string, pool PoolSettings) (*sql.DB, error) {
	config, err := converter.Convert(dsn)
	if err != nil {
		return nil, err
	}

	connector, err := mysql.NewConnector(config)
	if err != nil {
		return nil, fmt.Errorf(errorDSNFormat, err)
	}

	db := sql.OpenDB(NewVerifyingConnector(connector, SystemClock{}, pool.VerifyAfter))
	pool.ApplyTo(db)

	return db, nil
}
