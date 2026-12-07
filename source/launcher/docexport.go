package main

// Saving the translation of a document as .docx or .odt (1.5; the author's decisions of 24.11.2026 and 02.12.2026).
// The page sends the pages — titles and rows of the original and the translation — and the launcher writes the file:
// a zip of XML parts, only the standard library, as the reading of such files (doctext.go).
//   - "translation": a heading per page (when there are several) and the paragraphs of the translation.
//   - "table" (with the original): a table in two columns per page, the original on the left and the translation on
//     the right, row by row (the page makes a row of every paragraph, or of a part that the model translated as a whole
//     when the numbers of its paragraphs differ).
//   - "pages" (the author's request of 07.12.2026): page by page the original, then the translation, each after its
//     label (the two cells of the header row: "Original · German", "Translation · Russian").
//   - "source" (the same request): the text of the pages alone — recognized by the model or taken from the file.
//   - Formulas stay LaTeX between $ (as in the window); a line break inside a paragraph stays a line break.
//   - Every paragraph knows its language (spelling, hyphenation; Arabic — right to left).

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"hash/crc32"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	maxExportRequest = 32 << 20 // the texts of the pages (JSON)
	mimeDocx         = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	mimeOdt          = "application/vnd.oasis.opendocument.text"
)

type exportRow struct {
	Src string `json:"src"`
	Tgt string `json:"tgt"`
}

type exportPage struct {
	Title   string      `json:"title"`    // "Страница 2" in the language of the interface; empty — no heading
	SrcLang string      `json:"src_lang"` // the languages of the texts (codes of the page: ru, en, …); may be empty
	TgtLang string      `json:"tgt_lang"`
	Rows    []exportRow `json:"rows"`
}

// exportRequest: the body of POST /api/docexport.
type exportRequest struct {
	Format  string       `json:"format"`   // "docx" or "odt"
	Title   string       `json:"title"`    // the name of the document: the title in the properties of the file
	Layout  string       `json:"layout"`   // "translation", "table", "pages" or "source" (above); empty — by with_src
	WithSrc bool         `json:"with_src"` // without a layout: true — "table" (the first 1.5 test builds)
	Head    []string     `json:"head"`     // "table": the header row (two cells); "pages": the two labels; empty — none
	Pages   []exportPage `json:"pages"`
}

// exportLayouts: what the file holds (exportRequest.Layout).
var exportLayouts = map[string]bool{"translation": true, "table": true, "pages": true, "source": true}

func (a *App) docExportRoutes(mux *http.ServeMux) {
	// The answer is the file itself; the page saves it under its own name.
	mux.HandleFunc("/api/docexport", a.post(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxExportRequest+1))
		if err != nil || len(body) > maxExportRequest {
			jsonError(w, 413, "the document is too large")
			return
		}
		var req exportRequest
		if err := json.Unmarshal(body, &req); err != nil {
			jsonError(w, 400, "bad request")
			return
		}
		data, ctype, err := docExport(&req, time.Now())
		if err != nil {
			jsonError(w, 400, err.Error())
			return
		}
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(200)
		_, _ = w.Write(data)
	}))
}

// docExport writes the file; it returns the bytes and their media type.
func docExport(req *exportRequest, now time.Time) ([]byte, string, error) {
	if req.Layout == "" {
		req.Layout = "translation"
		if req.WithSrc {
			req.Layout = "table"
		}
	}
	if !exportLayouts[req.Layout] {
		return nil, "", errors.New("unknown layout")
	}
	pages := exportPages(req)
	if len(pages) == 0 {
		return nil, "", errors.New("nothing to save")
	}
	switch req.Format {
	case "docx":
		b, err := writeDocx(req, pages, now)
		return b, mimeDocx, err
	case "odt":
		b, err := writeOdt(req, pages, now)
		return b, mimeOdt, err
	}
	return nil, "", errors.New("unknown format")
}

// exportPages: the pages with something to write (the translation alone — with a translation, the text alone — with
// a text), clean texts; the layout is known (docExport).
func exportPages(req *exportRequest) []exportPage {
	var out []exportPage
	for _, p := range req.Pages {
		q := exportPage{Title: oneLine(xmlClean(p.Title)), SrcLang: p.SrcLang, TgtLang: p.TgtLang}
		has := false
		for _, r := range p.Rows {
			r.Src, r.Tgt = cleanBlock(r.Src), cleanBlock(r.Tgt)
			if req.Layout == "translation" {
				r.Src = ""
			}
			if req.Layout == "source" {
				r.Tgt = ""
			}
			if r.Src == "" && r.Tgt == "" {
				continue
			}
			q.Rows = append(q.Rows, r)
			has = true
		}
		if has {
			out = append(out, q)
		}
	}
	return out
}

var (
	blankLines = regexp.MustCompile(`\n[ \t\x{00A0}]*\n\s*`)
	lineEnds   = strings.NewReplacer("\r\n", "\n", "\r", "\n", " ", "\n", " ", "\n\n")
)

// cleanBlock: a text of the page — line ends \n, no characters that XML cannot hold, no blank lines around.
func cleanBlock(s string) string { return strings.TrimSpace(lineEnds.Replace(xmlClean(s))) }

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// paragraphs of a text: divided by blank lines; a single line end stays inside its paragraph.
func paragraphs(s string) []string {
	var out []string
	for _, p := range blankLines.Split(s, -1) {
		if p = strings.Trim(p, " \t\n"); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// xmlClean drops the characters that XML 1.0 does not allow (control characters, broken UTF-8).
func xmlClean(s string) string {
	ok := true
	for _, r := range s {
		if !xmlChar(r) {
			ok = false
			break
		}
	}
	if ok {
		return s
	}
	return strings.Map(func(r rune) rune {
		if xmlChar(r) {
			return r
		}
		return -1
	}, s)
}

// xmlChar: a character XML may hold. U+FFFD is left out too: it is what broken UTF-8 reads as.
func xmlChar(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFC) ||
		(r >= 0x10000 && r <= 0x10FFFF)
}

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")

func xmlText(s string) string { return xmlEscaper.Replace(s) }

// langTag: the language and country of a code of the page (the countries of its voices and variants: Brazilian
// Portuguese, Simplified Chinese). Latin — only the language.
var langTags = map[string][2]string{
	"ru": {"ru", "RU"}, "en": {"en", "US"}, "de": {"de", "DE"}, "fr": {"fr", "FR"}, "es": {"es", "ES"},
	"el": {"el", "GR"}, "zh": {"zh", "CN"}, "la": {"la", ""}, "sv": {"sv", "SE"}, "it": {"it", "IT"},
	"pt": {"pt", "BR"}, "ar": {"ar", "SA"}, "ja": {"ja", "JP"}, "ko": {"ko", "KR"}, "hi": {"hi", "IN"},
}

// langScript: which group of fonts a language uses in Word and LibreOffice: western, Asian or complex.
func langScript(lang string) string {
	switch lang {
	case "zh", "ja", "ko":
		return "asian"
	case "ar", "hi":
		return "complex"
	}
	return "western"
}

func langTag(lang string) string {
	t, ok := langTags[lang]
	if !ok {
		return ""
	}
	if t[1] == "" {
		return t[0]
	}
	return t[0] + "-" + t[1]
}

// ---------------------------------------------------------------- zip

type zipPart struct {
	name string
	data string
}

func writeZip(parts []zipPart, now time.Time, storedFirst bool) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i, p := range parts {
		var w io.Writer
		var err error
		if i == 0 && storedFirst {
			// ODF: «mimetype» first, not compressed, without extra fields — programs read the type at offset 38
			h := &zip.FileHeader{Name: p.name, Method: zip.Store, CRC32: crc32.ChecksumIEEE([]byte(p.data)),
				CompressedSize64: uint64(len(p.data)), UncompressedSize64: uint64(len(p.data))}
			w, err = zw.CreateRaw(h)
		} else {
			w, err = zw.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Deflate, Modified: now})
		}
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(w, p.data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ---------------------------------------------------------------- DOCX (Office Open XML)

const docxNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

func writeDocx(req *exportRequest, pages []exportPage, now time.Time) ([]byte, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<w:document ` + docxNS + `><w:body>`)
	for _, p := range pages {
		if p.Title != "" {
			docxPara(&b, "Heading1", "", p.Title)
		}
		switch req.Layout {
		case "table":
			docxTable(&b, req.Head, p)
			b.WriteString(`<w:p/>`) // a table needs a paragraph after it (and two tables must not touch)
		case "pages":
			for i, part := range pageParts(p) {
				if part.text == "" {
					continue
				}
				if label := exportLabel(req, i); label != "" {
					docxPara(&b, "TtLabel", "", label)
				}
				for _, para := range paragraphs(part.text) {
					docxPara(&b, "", part.lang, para)
				}
			}
		default:
			for _, r := range p.Rows {
				text, lang := r.Tgt, p.TgtLang
				if req.Layout == "source" {
					text, lang = r.Src, p.SrcLang
				}
				for _, para := range paragraphs(text) {
					docxPara(&b, "", lang, para)
				}
			}
		}
	}
	// A4, margins 2 cm: the text is 9638 twips wide — two columns of 4819
	b.WriteString(`<w:sectPr><w:pgSz w:w="11906" w:h="16838"/>` +
		`<w:pgMar w:top="1134" w:right="1134" w:bottom="1134" w:left="1134" w:header="567" w:footer="567" w:gutter="0"/>` +
		`</w:sectPr></w:body></w:document>`)
	stamp := now.UTC().Format("2006-01-02T15:04:05Z")
	return writeZip([]zipPart{
		{"[Content_Types].xml", docxContentTypes},
		{"_rels/.rels", docxRels},
		{"word/_rels/document.xml.rels", docxDocRels},
		{"word/document.xml", b.String()},
		{"word/styles.xml", docxStyles},
		{"docProps/core.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
			`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
			`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" ` +
			`xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
			`<dc:title>` + xmlText(oneLine(xmlClean(req.Title))) + `</dc:title>` +
			`<dcterms:created xsi:type="dcterms:W3CDTF">` + stamp + `</dcterms:created>` +
			`<dcterms:modified xsi:type="dcterms:W3CDTF">` + stamp + `</dcterms:modified></cp:coreProperties>`},
		{"docProps/app.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
			`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties">` +
			`<Application>Ttranslator ` + appVersion + `</Application></Properties>`},
	}, now, false)
}

// pagePart: the original or the translation of a page, whole (the "pages" layout).
type pagePart struct{ text, lang string }

// pageParts: the original and the translation of a page — the rows joined (the page sends the whole texts, older pages
// may send rows of paragraphs).
func pageParts(p exportPage) [2]pagePart {
	var src, tgt []string
	for _, r := range p.Rows {
		if r.Src != "" {
			src = append(src, r.Src)
		}
		if r.Tgt != "" {
			tgt = append(tgt, r.Tgt)
		}
	}
	return [2]pagePart{{strings.Join(src, "\n\n"), p.SrcLang}, {strings.Join(tgt, "\n\n"), p.TgtLang}}
}

// exportLabel: the label of the original (0) or the translation (1) in the "pages" layout; empty — none.
func exportLabel(req *exportRequest, i int) string {
	if len(req.Head) != 2 {
		return ""
	}
	return oneLine(xmlClean(req.Head[i]))
}

// docxPara: a paragraph; a line end inside it — a line break, a tab — a tab.
func docxPara(b *strings.Builder, style, lang, text string) {
	b.WriteString(`<w:p>`)
	rtl := lang == "ar"
	if style != "" || rtl {
		b.WriteString(`<w:pPr>`)
		if style != "" {
			b.WriteString(`<w:pStyle w:val="` + style + `"/>`)
		}
		if rtl {
			b.WriteString(`<w:bidi/>`)
		}
		b.WriteString(`</w:pPr>`)
	}
	if text == "" {
		b.WriteString(`</w:p>`)
		return
	}
	b.WriteString(`<w:r>`)
	if tag := langTag(lang); tag != "" {
		b.WriteString(`<w:rPr>`)
		if rtl {
			b.WriteString(`<w:rtl/>`)
		}
		switch langScript(lang) {
		case "asian":
			b.WriteString(`<w:lang w:eastAsia="` + tag + `"/>`)
		case "complex":
			b.WriteString(`<w:lang w:bidi="` + tag + `"/>`)
		default:
			b.WriteString(`<w:lang w:val="` + tag + `"/>`)
		}
		b.WriteString(`</w:rPr>`)
	}
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			b.WriteString(`<w:br/>`)
		}
		for j, seg := range strings.Split(line, "\t") {
			if j > 0 {
				b.WriteString(`<w:tab/>`)
			}
			if seg != "" {
				b.WriteString(`<w:t xml:space="preserve">` + xmlText(seg) + `</w:t>`)
			}
		}
	}
	b.WriteString(`</w:r></w:p>`)
}

func docxTable(b *strings.Builder, head []string, p exportPage) {
	b.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="TtGrid"/><w:tblW w:w="5000" w:type="pct"/><w:tblLayout w:type="fixed"/>` +
		`<w:tblLook w:val="0420" w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="1" w:noVBand="1"/>` +
		`</w:tblPr><w:tblGrid><w:gridCol w:w="4819"/><w:gridCol w:w="4819"/></w:tblGrid>`)
	if len(head) == 2 {
		b.WriteString(`<w:tr><w:trPr><w:tblHeader/></w:trPr>`)
		docxCell(b, "TtHead", "", oneLine(xmlClean(head[0])), true)
		docxCell(b, "TtHead", "", oneLine(xmlClean(head[1])), true)
		b.WriteString(`</w:tr>`)
	}
	for _, r := range p.Rows {
		b.WriteString(`<w:tr>`)
		docxCell(b, "TtCell", p.SrcLang, r.Src, false)
		docxCell(b, "TtCell", p.TgtLang, r.Tgt, false)
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)
}

func docxCell(b *strings.Builder, style, lang, text string, head bool) {
	b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="2500" w:type="pct"/>`)
	if head {
		b.WriteString(`<w:shd w:val="clear" w:color="auto" w:fill="F2F2F2"/>`)
	}
	b.WriteString(`</w:tcPr>`)
	paras := paragraphs(text)
	if len(paras) == 0 {
		paras = []string{""} // a cell ends with a paragraph
	}
	for _, para := range paras {
		docxPara(b, style, lang, para)
	}
	b.WriteString(`</w:tc>`)
}

const docxContentTypes = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
	`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
	`<Default Extension="xml" ContentType="application/xml"/>` +
	`<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>` +
	`<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>` +
	`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
	`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/>` +
	`</Types>`

const docxRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>` +
	`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
	`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties" Target="docProps/app.xml"/>` +
	`</Relationships>`

const docxDocRels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
	`</Relationships>`

// The styles: «Normal» 11 pt; «Heading 1» for the pages; the table — thin grey lines, a grey header row that
// repeats on every printed page; paragraphs in the table a little closer together; «Text Label» — the label of the
// original and of the translation in the "pages" layout (bold, grey, kept with the text after it).
const docxStyles = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles ` + docxNS + `>` +
	`<w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/></w:rPr></w:rPrDefault>` +
	`<w:pPrDefault><w:pPr><w:spacing w:after="160" w:line="259" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
	`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>` +
	`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/>` +
	`<w:pPr><w:keepNext/><w:keepLines/><w:spacing w:before="360" w:after="120"/><w:outlineLvl w:val="0"/></w:pPr>` +
	`<w:rPr><w:b/><w:bCs/><w:sz w:val="28"/><w:szCs w:val="28"/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:customStyle="1" w:styleId="TtCell"><w:name w:val="Table Text"/><w:basedOn w:val="Normal"/><w:qFormat/>` +
	`<w:pPr><w:spacing w:after="80" w:line="240" w:lineRule="auto"/></w:pPr></w:style>` +
	`<w:style w:type="paragraph" w:customStyle="1" w:styleId="TtHead"><w:name w:val="Table Heading"/><w:basedOn w:val="TtCell"/><w:qFormat/>` +
	`<w:pPr><w:keepNext/></w:pPr><w:rPr><w:b/><w:bCs/></w:rPr></w:style>` +
	`<w:style w:type="paragraph" w:customStyle="1" w:styleId="TtLabel"><w:name w:val="Text Label"/><w:basedOn w:val="Normal"/><w:next w:val="Normal"/><w:qFormat/>` +
	`<w:pPr><w:keepNext/><w:spacing w:before="200" w:after="80"/></w:pPr><w:rPr><w:b/><w:bCs/><w:color w:val="595959"/></w:rPr></w:style>` +
	`<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/><w:uiPriority w:val="99"/><w:semiHidden/>` +
	`<w:tblPr><w:tblInd w:w="0" w:type="dxa"/><w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="108" w:type="dxa"/>` +
	`<w:bottom w:w="0" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
	`<w:style w:type="table" w:styleId="TtGrid"><w:name w:val="Table Grid"/><w:basedOn w:val="TableNormal"/>` +
	`<w:tblPr><w:tblBorders>` +
	`<w:top w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/><w:left w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/>` +
	`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/><w:right w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/>` +
	`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/><w:insideV w:val="single" w:sz="4" w:space="0" w:color="BFBFBF"/>` +
	`</w:tblBorders><w:tblCellMar><w:top w:w="57" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="57" w:type="dxa"/>` +
	`<w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
	`</w:styles>`

// ---------------------------------------------------------------- ODT (OpenDocument)

const odfNS = `xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" ` +
	`xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" ` +
	`xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" ` +
	`xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" ` +
	`xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"`

func writeOdt(req *exportRequest, pages []exportPage, now time.Time) ([]byte, error) {
	// the paragraph styles of the languages in the file: P_ru, C_ru (in a table cell), …
	var langs []string
	seen := map[string]bool{}
	use := func(l string) {
		if langTag(l) != "" && !seen[l] {
			seen[l] = true
			langs = append(langs, l)
		}
	}
	for _, p := range pages {
		if req.Layout != "translation" {
			use(p.SrcLang)
		}
		if req.Layout != "source" {
			use(p.TgtLang)
		}
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<office:document-content ` + odfNS + ` office:version="1.2"><office:automatic-styles>`)
	b.WriteString(`<style:style style:name="Tt_Table" style:family="table"><style:table-properties style:width="17cm" table:align="margins"/></style:style>` +
		`<style:style style:name="Tt_Col" style:family="table-column"><style:table-column-properties style:column-width="8.5cm"/></style:style>` +
		`<style:style style:name="Tt_Cell" style:family="table-cell"><style:table-cell-properties fo:padding="0.1cm" fo:border="0.5pt solid #bfbfbf"/></style:style>` +
		`<style:style style:name="Tt_HeadCell" style:family="table-cell"><style:table-cell-properties fo:background-color="#f2f2f2" fo:padding="0.1cm" fo:border="0.5pt solid #bfbfbf"/></style:style>` +
		`<style:style style:name="Tt_Label" style:family="paragraph" style:parent-style-name="Standard">` +
		`<style:paragraph-properties fo:margin-top="0.35cm" fo:margin-bottom="0.14cm" fo:keep-with-next="always"/>` +
		`<style:text-properties fo:color="#595959" fo:font-weight="bold" style:font-weight-asian="bold" style:font-weight-complex="bold"/></style:style>`)
	for _, l := range langs {
		for _, kind := range [][2]string{{"P_", "Standard"}, {"C_", "Table_20_Contents"}} {
			b.WriteString(`<style:style style:name="` + kind[0] + l + `" style:family="paragraph" style:parent-style-name="` + kind[1] + `">`)
			if l == "ar" {
				// LibreOffice writes a right-to-left paragraph so (its «end» is the right side)
				b.WriteString(`<style:paragraph-properties fo:text-align="end" style:justify-single-word="false" style:writing-mode="rl-tb"/>`)
			}
			b.WriteString(odtLangProps(l) + `</style:style>`)
		}
	}
	b.WriteString(`</office:automatic-styles><office:body><office:text>`)
	for i, p := range pages {
		if p.Title != "" {
			b.WriteString(`<text:h text:style-name="Heading_20_1" text:outline-level="1">` + odtText(p.Title) + `</text:h>`)
		}
		if req.Layout == "pages" {
			for k, part := range pageParts(p) {
				if part.text == "" {
					continue
				}
				if label := exportLabel(req, k); label != "" {
					b.WriteString(`<text:p text:style-name="Tt_Label">` + odtText(label) + `</text:p>`)
				}
				for _, para := range paragraphs(part.text) {
					b.WriteString(`<text:p text:style-name="` + odtStyle("P_", "Standard", part.lang) + `">` + odtText(para) + `</text:p>`)
				}
			}
			continue
		}
		if req.Layout == "table" {
			b.WriteString(`<table:table table:name="Page` + strconv.Itoa(i+1) + `" table:style-name="Tt_Table">` +
				`<table:table-column table:style-name="Tt_Col" table:number-columns-repeated="2"/>`)
			if len(req.Head) == 2 {
				b.WriteString(`<table:table-header-rows><table:table-row>`)
				for _, h := range req.Head {
					b.WriteString(`<table:table-cell table:style-name="Tt_HeadCell" office:value-type="string">` +
						`<text:p text:style-name="Table_20_Heading">` + odtText(oneLine(xmlClean(h))) + `</text:p></table:table-cell>`)
				}
				b.WriteString(`</table:table-row></table:table-header-rows>`)
			}
			for _, r := range p.Rows {
				b.WriteString(`<table:table-row>`)
				odtCell(&b, p.SrcLang, r.Src)
				odtCell(&b, p.TgtLang, r.Tgt)
				b.WriteString(`</table:table-row>`)
			}
			b.WriteString(`</table:table>`)
			continue
		}
		for _, r := range p.Rows {
			text, lang := r.Tgt, p.TgtLang
			if req.Layout == "source" {
				text, lang = r.Src, p.SrcLang
			}
			for _, para := range paragraphs(text) {
				b.WriteString(`<text:p text:style-name="` + odtStyle("P_", "Standard", lang) + `">` + odtText(para) + `</text:p>`)
			}
		}
	}
	b.WriteString(`</office:text></office:body></office:document-content>`)
	stamp := now.UTC().Format("2006-01-02T15:04:05")
	return writeZip([]zipPart{
		{"mimetype", mimeOdt},
		{"META-INF/manifest.xml", odtManifest},
		{"content.xml", b.String()},
		{"styles.xml", odtStyles},
		{"meta.xml", `<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
			`<office:document-meta xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" ` +
			`xmlns:meta="urn:oasis:names:tc:opendocument:xmlns:meta:1.0" xmlns:dc="http://purl.org/dc/elements/1.1/" office:version="1.2">` +
			`<office:meta><meta:generator>Ttranslator/` + appVersion + `</meta:generator>` +
			`<dc:title>` + xmlText(oneLine(xmlClean(req.Title))) + `</dc:title>` +
			`<meta:creation-date>` + stamp + `</meta:creation-date><dc:date>` + stamp + `</dc:date></office:meta></office:document-meta>`},
	}, now, true)
}

func odtStyle(prefix, plain, lang string) string {
	if langTag(lang) == "" {
		return plain
	}
	return prefix + lang
}

func odtLangProps(lang string) string {
	t := langTags[lang]
	country := func(attr string) string {
		if t[1] == "" {
			return ""
		}
		return ` ` + attr + `="` + t[1] + `"`
	}
	switch langScript(lang) {
	case "asian":
		return `<style:text-properties style:language-asian="` + t[0] + `"` + country("style:country-asian") + `/>`
	case "complex":
		return `<style:text-properties style:language-complex="` + t[0] + `"` + country("style:country-complex") + `/>`
	}
	return `<style:text-properties fo:language="` + t[0] + `"` + country("fo:country") + `/>`
}

func odtCell(b *strings.Builder, lang, text string) {
	b.WriteString(`<table:table-cell table:style-name="Tt_Cell" office:value-type="string">`)
	paras := paragraphs(text)
	if len(paras) == 0 {
		paras = []string{""}
	}
	for _, para := range paras {
		b.WriteString(`<text:p text:style-name="` + odtStyle("C_", "Table_20_Contents", lang) + `">` + odtText(para) + `</text:p>`)
	}
	b.WriteString(`</table:table-cell>`)
}

// odtText: OpenDocument joins spaces, so the spaces of a run after the first one (and a space at the start of a line
// or after a tab) are written as text:s; a line end — a line break, a tab — a tab.
func odtText(s string) string {
	var b strings.Builder
	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			b.WriteString(`<text:line-break/>`)
		}
		rs := []rune(line)
		plain := 0 // the start of the text not written yet
		flush := func(end int) {
			b.WriteString(xmlText(string(rs[plain:end])))
		}
		for k := 0; k < len(rs); {
			switch rs[k] {
			case '\t':
				flush(k)
				b.WriteString(`<text:tab/>`)
				k++
				plain = k
			case ' ':
				n := 0
				for k+n < len(rs) && rs[k+n] == ' ' {
					n++
				}
				if n == 1 && k > 0 && rs[k-1] != '\t' {
					k++ // a single space after text: as it is
					continue
				}
				flush(k)
				extra := n
				if k > 0 && rs[k-1] != '\t' {
					b.WriteByte(' ')
					extra--
				}
				if extra == 1 {
					b.WriteString(`<text:s/>`)
				} else {
					b.WriteString(`<text:s text:c="` + strconv.Itoa(extra) + `"/>`)
				}
				k += n
				plain = k
			default:
				k++
			}
		}
		flush(len(rs))
	}
	return b.String()
}

const odtManifest = `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.2">` +
	`<manifest:file-entry manifest:full-path="/" manifest:version="1.2" manifest:media-type="` + mimeOdt + `"/>` +
	`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>` +
	`<manifest:file-entry manifest:full-path="styles.xml" manifest:media-type="text/xml"/>` +
	`<manifest:file-entry manifest:full-path="meta.xml" manifest:media-type="text/xml"/>` +
	`</manifest:manifest>`

// The styles: paragraphs 11 pt; «Heading 1» for the pages; the table styles of LibreOffice; A4, margins 2 cm.
const odtStyles = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-styles ` + odfNS + ` office:version="1.2"><office:styles>` +
	`<style:default-style style:family="paragraph"><style:paragraph-properties fo:margin-top="0cm" fo:margin-bottom="0.21cm"/>` +
	`<style:text-properties fo:font-size="11pt" style:font-size-asian="11pt" style:font-size-complex="11pt"/></style:default-style>` +
	`<style:style style:name="Standard" style:family="paragraph" style:class="text"/>` +
	`<style:style style:name="Heading_20_1" style:display-name="Heading 1" style:family="paragraph" style:parent-style-name="Standard" ` +
	`style:next-style-name="Standard" style:default-outline-level="1" style:class="text">` +
	`<style:paragraph-properties fo:margin-top="0.42cm" fo:margin-bottom="0.21cm" fo:keep-with-next="always"/>` +
	`<style:text-properties fo:font-size="14pt" fo:font-weight="bold" style:font-size-asian="14pt" style:font-weight-asian="bold" ` +
	`style:font-size-complex="14pt" style:font-weight-complex="bold"/></style:style>` +
	`<style:style style:name="Table_20_Contents" style:display-name="Table Contents" style:family="paragraph" ` +
	`style:parent-style-name="Standard" style:class="extra"><style:paragraph-properties fo:margin-bottom="0.14cm"/></style:style>` +
	`<style:style style:name="Table_20_Heading" style:display-name="Table Heading" style:family="paragraph" ` +
	`style:parent-style-name="Table_20_Contents" style:class="extra">` +
	`<style:text-properties fo:font-weight="bold" style:font-weight-asian="bold" style:font-weight-complex="bold"/></style:style>` +
	`</office:styles><office:automatic-styles><style:page-layout style:name="Tt_Page">` +
	`<style:page-layout-properties fo:page-width="21cm" fo:page-height="29.7cm" style:print-orientation="portrait" ` +
	`fo:margin-top="2cm" fo:margin-bottom="2cm" fo:margin-left="2cm" fo:margin-right="2cm"/></style:page-layout>` +
	`</office:automatic-styles><office:master-styles><style:master-page style:name="Standard" style:page-layout-name="Tt_Page"/>` +
	`</office:master-styles></office:document-styles>`
