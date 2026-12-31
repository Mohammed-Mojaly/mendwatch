// Package xlsx writes small, formatted Excel workbooks. Text is always stored
// as text, so a value that starts with "=" is never run as a formula.
package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// Style is how a cell looks.
type Style int

// The available styles; their order matches cellXfs in the stylesheet.
const (
	Plain Style = iota
	Header
	Red
	Amber
	Green
	Bold
	Link
)

const maxCell = 32000 // Excel refuses more than 32,767 characters

// Cell is one value.
type Cell struct {
	Text   string
	Number int
	IsNum  bool
	Style  Style
	URL    string // makes the cell a link; only http and https are linked
}

// Text is a plain text cell.
func Text(s string) Cell { return Cell{Text: s} }

// Number is a numeric cell.
func Number(n int) Cell { return Cell{Number: n, IsNum: true} }

// Column is a heading and its width in characters.
type Column struct {
	Title string
	Width int
}

// Sheet is one tab: a frozen, filterable header row and its rows.
type Sheet struct {
	Name    string
	Columns []Column
	Rows    [][]Cell
}

const (
	head  = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	main  = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"`
	docNS = `http://schemas.openxmlformats.org/officeDocument/2006/relationships`
	pkgNS = `http://schemas.openxmlformats.org/package/2006/relationships`
)

const styles = head + `<styleSheet ` + main + `>
<fonts count="7">
<font><sz val="11"/><name val="Calibri"/></font>
<font><b/><sz val="11"/><color rgb="FFFFFFFF"/><name val="Calibri"/></font>
<font><b/><sz val="11"/><color rgb="FF9C0006"/><name val="Calibri"/></font>
<font><b/><sz val="11"/><color rgb="FF7F6000"/><name val="Calibri"/></font>
<font><b/><sz val="11"/><color rgb="FF006100"/><name val="Calibri"/></font>
<font><b/><sz val="11"/><name val="Calibri"/></font>
<font><u/><sz val="11"/><color rgb="FF0563C1"/><name val="Calibri"/></font>
</fonts>
<fills count="6">
<fill><patternFill patternType="none"/></fill>
<fill><patternFill patternType="gray125"/></fill>
<fill><patternFill patternType="solid"><fgColor rgb="FF0F766E"/></patternFill></fill>
<fill><patternFill patternType="solid"><fgColor rgb="FFFFC7CE"/></patternFill></fill>
<fill><patternFill patternType="solid"><fgColor rgb="FFFFEB9C"/></patternFill></fill>
<fill><patternFill patternType="solid"><fgColor rgb="FFC6EFCE"/></patternFill></fill>
</fills>
<borders count="1"><border/></borders>
<cellStyleXfs count="1"><xf/></cellStyleXfs>
<cellXfs count="7">
<xf applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf>
<xf fontId="1" fillId="2" applyFont="1" applyFill="1" applyAlignment="1"><alignment vertical="center"/></xf>
<xf fontId="2" fillId="3" applyFont="1" applyFill="1" applyAlignment="1"><alignment vertical="top"/></xf>
<xf fontId="3" fillId="4" applyFont="1" applyFill="1" applyAlignment="1"><alignment vertical="top"/></xf>
<xf fontId="4" fillId="5" applyFont="1" applyFill="1" applyAlignment="1"><alignment vertical="top"/></xf>
<xf fontId="5" applyFont="1" applyAlignment="1"><alignment vertical="top" wrapText="1"/></xf>
<xf fontId="6" applyFont="1" applyAlignment="1"><alignment vertical="top"/></xf>
</cellXfs>
<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>
</styleSheet>`

// Write writes the workbook. Sheet names must be unique and at most 31 characters.
func Write(w io.Writer, sheets []Sheet) error {
	z := zip.NewWriter(w)
	var types, list, rels strings.Builder
	for i, s := range sheets {
		n := i + 1
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&list, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, esc(s.Name), n, n)
		fmt.Fprintf(&rels, `<Relationship Id="rId%d" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, n, docNS, n)
	}
	files := [][2]string{
		{"[Content_Types].xml", head + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` + types.String() + `</Types>`},
		{"_rels/.rels", head + `<Relationships xmlns="` + pkgNS + `"><Relationship Id="rId1" Type="` + docNS + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", head + `<workbook ` + main + ` xmlns:r="` + docNS + `"><sheets>` + list.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", head + `<Relationships xmlns="` + pkgNS + `">` + rels.String() +
			fmt.Sprintf(`<Relationship Id="rId%d" Type="%s/styles" Target="styles.xml"/></Relationships>`, len(sheets)+1, docNS)},
		{"xl/styles.xml", styles},
	}
	for i, s := range sheets {
		body, links := sheetXML(s)
		files = append(files, [2]string{fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), body})
		if links != "" {
			files = append(files, [2]string{fmt.Sprintf("xl/worksheets/_rels/sheet%d.xml.rels", i+1),
				head + `<Relationships xmlns="` + pkgNS + `">` + links + `</Relationships>`})
		}
	}
	for _, f := range files {
		part, err := z.Create(f[0])
		if err != nil {
			return err
		}
		if _, err := io.WriteString(part, f[1]); err != nil {
			return err
		}
	}
	return z.Close()
}

func sheetXML(s Sheet) (body, rels string) {
	var b, refs, targets strings.Builder
	last := column(len(s.Columns)-1) + fmt.Sprint(len(s.Rows)+1)
	b.WriteString(head + `<worksheet ` + main + ` xmlns:r="` + docNS + `"><sheetViews><sheetView workbookViewId="0">` +
		`<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>`)
	header := make([]Cell, len(s.Columns))
	for i, c := range s.Columns {
		fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, c.Width)
		header[i] = Cell{Text: c.Title, Style: Header}
	}
	b.WriteString(`</cols><sheetData>`)
	links := 0
	for r, row := range append([][]Cell{header}, s.Rows...) {
		fmt.Fprintf(&b, `<row r="%d">`, r+1)
		for i, c := range row {
			ref := column(i) + fmt.Sprint(r+1)
			web := strings.HasPrefix(c.URL, "https://") || strings.HasPrefix(c.URL, "http://")
			if web && links < 60000 { // Excel's limit is 65,530
				links++
				c.Style = Link
				fmt.Fprintf(&refs, `<hyperlink ref="%s" r:id="rId%d"/>`, ref, links)
				fmt.Fprintf(&targets, `<Relationship Id="rId%d" Type="%s/hyperlink" Target="%s" TargetMode="External"/>`, links, docNS, esc(c.URL))
			}
			if c.IsNum {
				fmt.Fprintf(&b, `<c r="%s" s="%d"><v>%d</v></c>`, ref, c.Style, c.Number)
				continue
			}
			text := []rune(c.Text)
			if len(text) > maxCell {
				text = text[:maxCell]
			}
			fmt.Fprintf(&b, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, c.Style, esc(string(text)))
		}
		b.WriteString(`</row>`)
	}
	fmt.Fprintf(&b, `</sheetData><autoFilter ref="A1:%s"/>`, last)
	if links > 0 {
		b.WriteString(`<hyperlinks>` + refs.String() + `</hyperlinks>`)
	}
	b.WriteString(`</worksheet>`)
	return b.String(), targets.String()
}

// column names a zero-based column: 0 is A, 26 is AA.
func column(i int) string {
	name := ""
	for i++; i > 0; i = (i - 1) / 26 {
		name = string(rune('A'+(i-1)%26)) + name
	}
	return name
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
