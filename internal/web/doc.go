// Package web serves the local dashboard on the loopback interface.
//
// The server binds only to 127.0.0.1, accepts only its own Host and Origin,
// and serves embedded assets and a small JSON API. It reads reports through
// the loader that the command passes in, the same one the terminal UI uses,
// so both views share the GitHub client's in-memory snapshots. It keeps no
// report cache of its own and never sends credentials or raw API rows to the
// browser. It writes no logs.
package web
