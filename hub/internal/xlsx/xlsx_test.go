package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	var b bytes.Buffer
	err := Write(&b, []Sheet{{Name: "A & B", Columns: []Column{{"Name", 20}, {"Count", 8}}, Rows: [][]Cell{
		{Text("=1+1 <x>\x00"), Number(3)},
		{{Text: "CVE", URL: "https://example.test/?a=1&b=2"}, {Text: "bad", URL: "javascript:alert(1)"}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		data, _ := io.ReadAll(r)
		parts[f.Name] = string(data)
		d := xml.NewDecoder(bytes.NewReader(data))
		for {
			if _, err := d.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
	}
	sheet := parts["xl/worksheets/sheet1.xml"]
	if !strings.Contains(sheet, "=1+1 &lt;x&gt;") || strings.Contains(sheet, "<f>") || !strings.Contains(sheet, "<v>3</v>") {
		t.Error(sheet)
	}
	rels := parts["xl/worksheets/_rels/sheet1.xml.rels"]
	if strings.Count(rels, "<Relationship ") != 1 || strings.Contains(rels, "javascript") {
		t.Error(rels)
	}
	if column(0) != "A" || column(25) != "Z" || column(26) != "AA" || column(52) != "BA" {
		t.Error("column names")
	}
}
