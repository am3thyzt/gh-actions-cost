// Package usage aggregates personal GitHub Actions billing usage into a
// monthly report.
//
// The package is pure: it performs no API calls or other I/O. Quantities and
// amounts are exact decimals. Values are rounded only when formatted for
// display.
package usage
