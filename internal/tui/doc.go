// Package tui is the keyboard-first terminal UI built with Bubble Tea.
//
// The model shows one monthly report at a time in four views: Overview,
// Daily, Repositories and Costs. It reads reports only through
// Config.Load: when it starts, on a month change and on refresh. Switching
// views, metrics, sorting and opening details work on the report already in
// memory. All calculations come from internal/usage.
package tui
