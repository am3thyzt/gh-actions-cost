// Package output writes a monthly usage report as JSON or CSV for scripts.
//
// Both formats come from the same Document, so they always agree. Numbers
// keep their full precision and carry no display symbols. Unknown values,
// such as a total with a missing source amount or a day that has not
// started, are null in JSON and empty in CSV, even though the report totals
// count missing contributions as zero. Keys are language-independent. Local
// budget targets are never exported.
package output
