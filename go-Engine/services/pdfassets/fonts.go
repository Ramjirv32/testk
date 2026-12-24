// Package pdfassets holds the fonts embedded by the PDF generators. DejaVu is
// used because it carries the Indian rupee sign (₹) and a wide Latin range;
// Georgia gives certificates the same serif look as the on-screen component.
package pdfassets

import _ "embed"

//go:embed fonts/DejaVuSans.ttf
var Regular []byte

//go:embed fonts/DejaVuSans-Bold.ttf
var Bold []byte

//go:embed fonts/Georgia.ttf
var Georgia []byte

//go:embed fonts/Georgia_Bold.ttf
var GeorgiaBold []byte

// Logo is the transparent TRU wordmark used on invoices, receipts, credit
// notes and certificates.
//
//go:embed trulogo.png
var Logo []byte
