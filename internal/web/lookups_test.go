package web

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// postXLSX uploads a one-sheet workbook built from rows as the "file" field.
func (e *testEnv) postXLSX(c *http.Client, path string, rows [][]any) (*http.Response, string) {
	e.t.Helper()
	f := excelize.NewFile()
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetSheetRow("Sheet1", cell, &row)
	}
	var book bytes.Buffer
	_ = f.Write(&book)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "list.xlsx")
	_, _ = fw.Write(book.Bytes())
	_ = mw.Close()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, e.srv.URL+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	return res, string(b)
}

// TestAssetGroupImport: asset groups come in from an Excel list; a title row,
// blank rows and repeats are skipped and existing names are left alone.
func TestAssetGroupImport(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	admin := e.login("admin@test.local")
	existing := must(e.q.ListActiveAssetGroups(ctx))[0].Name
	before := len(must(e.q.ListAssetGroups(ctx)))

	if res, _ := e.get(admin, "/admin/lookups/asset-groups/template.xlsx"); res.StatusCode != http.StatusOK {
		t.Fatalf("template: %d", res.StatusCode)
	}
	res, _ := e.postXLSX(admin, "/admin/lookups/asset-groups/import", [][]any{
		{"الاسم بالعربية *", "الاسم بالإنجليزية"},
		{"مضخات الحريق", "Fire pumps"},
		{"  مضخات   الحريق "},
		{},
		{existing, "ignored"},
		{"لوحات تجريبية للاستيراد"},
	})
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("import: %d", res.StatusCode)
	}
	if got := len(must(e.q.ListAssetGroups(ctx))); got != before+2 {
		t.Fatalf("want %d asset groups, got %d", before+2, got)
	}
	g := must(e.q.GetAssetGroupByName(ctx, "مضخات الحريق"))
	if g.NameEn != "Fire pumps" || !g.Active {
		t.Fatalf("imported group = %+v", g)
	}
	if _, body := e.get(admin, "/admin/lookups/asset-groups"); !strings.Contains(body, "الجديدة: مجموعتان") {
		t.Fatal("the result says how many were added")
	}

	// Viewers and inspectors can't import.
	insp := e.login("inspector@test.local")
	if res, _ := e.postXLSX(insp, "/admin/lookups/asset-groups/import", [][]any{{"x"}}); res.StatusCode != http.StatusForbidden {
		t.Fatalf("inspector import: %d", res.StatusCode)
	}
}
