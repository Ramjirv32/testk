package collegesvc

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gobackend/config"

	"github.com/xuri/excelize/v2"
	"go.mongodb.org/mongo-driver/bson"
)

// ImportTemplateColumns are the minimum + optional columns accepted by the
// Excel importer. Only college_name and country are required.
var ImportTemplateColumns = []string{
	"college_name", "country", "website", "city", "state", "notes",
}

// CollegeImportResult summarises an upload.
type CollegeImportResult struct {
	Rows     int      `json:"rows"`
	Inserted int      `json:"inserted"`
	Updated  int      `json:"updated"`
	Skipped  int      `json:"skipped"`
	Errors   []string `json:"errors"`
}

// BuildMyCollegeImportTemplate returns an .xlsx template with the required
// headers plus an example row and an instructions sheet.
func BuildMyCollegeImportTemplate() ([]byte, error) {
	f := excelize.NewFile()
	const sheet = "Colleges"
	idx, err := f.NewSheet(sheet)
	if err != nil {
		return nil, err
	}
	f.SetActiveSheet(idx)
	_ = f.DeleteSheet("Sheet1")

	for i, col := range ImportTemplateColumns {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, col)
	}
	example := []string{
		"Example University", "India", "https://example.edu", "Coimbatore", "Tamil Nadu",
		"Delete this example row before uploading.",
	}
	for i, v := range example {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue(sheet, cell, v)
	}
	// Column widths for readability.
	_ = f.SetColWidth(sheet, "A", "A", 38)
	_ = f.SetColWidth(sheet, "B", "B", 18)
	_ = f.SetColWidth(sheet, "C", "C", 32)
	_ = f.SetColWidth(sheet, "D", "D", 18)
	_ = f.SetColWidth(sheet, "E", "E", 18)
	_ = f.SetColWidth(sheet, "F", "F", 40)

	const help = "Instructions"
	_, _ = f.NewSheet(help)
	lines := [][]interface{}{
		{"How to use this template"},
		{"1. Keep the header row exactly as it is (college_name, country, website, city, state, notes)."},
		{"2. college_name and country are required. The rest are optional."},
		{"3. Delete the example row on the Colleges sheet."},
		{"4. Upload the saved .xlsx on My Colleges -> Import from Excel."},
		{"5. Existing colleges (same name + country) are updated, new ones are added."},
	}
	for r, row := range lines {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			_ = f.SetCellValue(help, cell, v)
		}
	}
	_ = f.SetColWidth(help, "A", "A", 100)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

const (
	maxImportRows = 10000
	maxImportCols = 50
)

// cleanImportValue trims, strips control characters and caps length so a
// crafted cell cannot bloat documents or smuggle terminal/control sequences.
func cleanImportValue(s string, max int) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r < 32 && r != '\t' {
			return -1
		}
		return r
	}, s)
	if max > 0 && len(s) > max {
		s = s[:max]
	}
	return s
}

func addImportError(res *CollegeImportResult, msg string) {
	if len(res.Errors) < 50 {
		res.Errors = append(res.Errors, msg)
	}
}

func normalizeImportHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.ReplaceAll(s, " ", "_")
	s = strings.ReplaceAll(s, "-", "_")
	return s
}

func isXLSX(data []byte) bool {
	return len(data) > 2 && data[0] == 'P' && data[1] == 'K'
}

func parseImportRows(data []byte) ([][]string, error) {
	if isXLSX(data) {
		f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{
			UnzipSizeLimit:    100 << 20,
			UnzipXMLSizeLimit: 10 << 20,
		})
		if err != nil {
			return nil, fmt.Errorf("could not open the Excel file: %w", err)
		}
		defer f.Close()
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, fmt.Errorf("the workbook has no sheets")
		}
		rows, err := f.GetRows(sheets[0])
		if err != nil {
			return nil, err
		}
		return rows, nil
	}
	// CSV fallback (Excel "Save as CSV").
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	return r.ReadAll()
}

var importExampleName = regexp.MustCompile(`(?i)^\s*example\s+university\s*$`)

// ImportMyCollegesFile parses an uploaded .xlsx/.csv and upserts the rows.
func ImportMyCollegesFile(data []byte) (CollegeImportResult, error) {
	var res CollegeImportResult
	res.Errors = []string{}
	rows, err := parseImportRows(data)
	if err != nil {
		return res, err
	}
	if len(rows) < 2 {
		return res, fmt.Errorf("the file has no data rows")
	}
	if len(rows)-1 > maxImportRows {
		return res, fmt.Errorf("too many rows: %d (maximum %d)", len(rows)-1, maxImportRows)
	}
	if len(rows[0]) > maxImportCols {
		return res, fmt.Errorf("too many columns: %d (maximum %d)", len(rows[0]), maxImportCols)
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		idx[normalizeImportHeader(h)] = i
	}
	if _, ok := idx["college_name"]; !ok {
		return res, fmt.Errorf("missing required column: college_name")
	}
	if _, ok := idx["country"]; !ok {
		return res, fmt.Errorf("missing required column: country")
	}
	maxLen := map[string]int{
		"college_name": 300, "country": 100, "website": 500,
		"city": 120, "state": 120, "notes": 2000,
	}
	get := func(row []string, key string) string {
		i, ok := idx[key]
		if !ok || i >= len(row) {
			return ""
		}
		return cleanImportValue(row[i], maxLen[key])
	}
	if err := initMyColleges(); err != nil {
		return res, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	seen := map[string]bool{}
	for r := 1; r < len(rows); r++ {
		row := rows[r]
		name := get(row, "college_name")
		country := get(row, "country")
		if name == "" && country == "" {
			continue
		}
		if importExampleName.MatchString(name) {
			res.Skipped++
			continue
		}
		res.Rows++
		if name == "" || country == "" {
			res.Skipped++
			addImportError(&res, fmt.Sprintf("row %d: college_name and country are required", r+1))
			continue
		}
		key := strings.ToLower(name) + "|" + strings.ToLower(country)
		if seen[key] {
			res.Skipped++
			addImportError(&res, fmt.Sprintf("row %d: duplicate of an earlier row (%s)", r+1, name))
			continue
		}
		seen[key] = true

		extra := bson.M{}
		for _, col := range []string{"website", "city", "state", "notes"} {
			if v := get(row, col); v != "" {
				extra[col] = v
			}
		}
		inserted, err := upsertImportedCollege(ctx, name, country, extra)
		if err != nil {
			res.Skipped++
			addImportError(&res, fmt.Sprintf("row %d: %v", r+1, err))
			continue
		}
		if inserted {
			res.Inserted++
		} else {
			res.Updated++
		}
	}
	return res, nil
}

// upsertImportedCollege matches on name+country (case-insensitive) and updates
// optional fields; otherwise it inserts with a country-aware slug.
func upsertImportedCollege(ctx context.Context, name, country string, extra bson.M) (bool, error) {
	filter := bson.M{
		"college_name": bson.M{"$regex": "^" + regexpQuote(name) + "$", "$options": "i"},
		"country":      bson.M{"$regex": "^" + regexpQuote(country) + "$", "$options": "i"},
	}
	var existing bson.M
	err := config.MyCollegesCollection.FindOne(ctx, filter).Decode(&existing)
	if err == nil {
		set := bson.M{"updated_at": time.Now().UTC()}
		for k, v := range extra {
			set[k] = v
		}
		_, uerr := config.MyCollegesCollection.UpdateOne(ctx, bson.M{"_id": existing["_id"]}, bson.M{"$set": set})
		return false, uerr
	}
	slug, serr := uniqueMyCollegeSlug(ctx, name, country)
	if serr != nil {
		return false, serr
	}
	doc := bson.M{
		"college_name": name,
		"college_slug": slug,
		"country":      country,
		"source":       "excel-upload",
		"status":       "active",
		"created_at":   time.Now().UTC(),
		"updated_at":   time.Now().UTC(),
	}
	for k, v := range extra {
		doc[k] = v
	}
	_, ierr := config.MyCollegesCollection.InsertOne(ctx, doc)
	return true, ierr
}
