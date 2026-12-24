package db

import (
	"database/sql"
	"time"
)

const (
	// maxOpenConns leaves room for several replicas under the default limit of the servers, which
	// is 151 connections for MySQL and 100 for PostgreSQL.
	maxOpenConns = 25

	// connMaxIdleTime closes the connections that were only needed for a peak.
	connMaxIdleTime = 5 * time.Minute
)

// ConfigurePool bounds the connections of a database handle and keeps them open between requests.
//
// Without a bound, a burst of requests opens connections until the server refuses them, and the
// requests fail instead of waiting for their turn. And database/sql only keeps two idle connections
// by default, so that concurrent requests keep closing connections and opening new ones.
func ConfigurePool(db *sql.DB) {
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	db.SetConnMaxIdleTime(connMaxIdleTime)
}
