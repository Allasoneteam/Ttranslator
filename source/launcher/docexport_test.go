package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

var exportNow = time.Date(2026, 12, 2, 10, 30, 0, 0, time.UTC)

func exportSample(format string, withSrc bool) *exportRequest {
	return &exportRequest{
		Format: format, Title: "Bericht <1> & Co.", WithSrc: withSrc,
		Head: []string{"Оригинал · немецкий", "Перевод · русский"},
		Pages: []exportPage{
			{Title: "Страница 1", SrcLang: "de", TgtLang: "ru", Rows: []exportRow{
				{Src: "Erster Absatz.", Tgt: "Первый абзац."},
				{Src: "Zweiter Absatz\nmit Zeilenumbruch.", Tgt: "Второй абзац\nс переносом строки."},
				{Src: "Formel $E = mc^2$ und\x01 <Tag>.", Tgt: "Формула $E = mc^2$ и <тег>."},
			}},
			{Title: "Страница 2", SrcLang: "de", TgtLang: "ru", Rows: []exportRow{
				{Src: "Ein Teil.\n\nZwei Absätze.", Tgt: "Часть целиком: два абзаца в одной ячейке."},
			}},
			{Title: "Страница 3", SrcLang: "de", TgtLang: "ru", Rows: []exportRow{{Src: "", Tgt: ""}}}, // nothing: skipped
		},
	}
}

func unzipParts(t *testing.T, data []byte) (map[string]string, []*zip.File) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		parts[f.Name] = string(b)
		if strings.HasSuffix(f.Name, ".xml") || strings.HasSuffix(f.Name, ".rels") {
			wellFormed(t, f.Name, b)
		}
	}
	return parts, zr.File
}

func wellFormed(t *testing.T, name string, b []byte) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("%s is not well-formed XML: %v", name, err)
		}
	}
}

// texts: the text of the elements named el (w:t or text:p …), in order.
func xmlTexts(t *testing.T, doc, el string) []string {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(doc))
	var out []string
	var cur *strings.Builder
	depth := 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		switch v := tok.(type) {
		case xml.StartElement:
			if v.Name.Local == el {
				if depth == 0 {
					cur = &strings.Builder{}
				}
				depth++
			} else if cur != nil && v.Name.Local == "br" || cur != nil && v.Name.Local == "line-break" {
				cur.WriteString("\n")
			} else if cur != nil && v.Name.Local == "s" {
				n := 1
				for _, a := range v.Attr {
					if a.Name.Local == "c" {
						_ = json.Unmarshal([]byte(a.Value), &n)
					}
				}
				cur.WriteString(strings.Repeat(" ", n))
			}
		case xml.EndElement:
			if v.Name.Local == el && cur != nil {
				depth--
				if depth == 0 {
					out = append(out, cur.String())
					cur = nil
				}
			}
		case xml.CharData:
			if cur != nil {
				cur.Write(v)
			}
		}
	}
}

func TestDocxWithOriginal(t *testing.T) {
	data, ctype, err := docExport(exportSample("docx", true), exportNow)
	if err != nil || ctype != mimeDocx {
		t.Fatalf("docExport: %v %q", err, ctype)
	}
	parts, files := unzipParts(t, data)
	if files[0].Name != "[Content_Types].xml" {
		t.Errorf("the first part is %s", files[0].Name)
	}
	for _, n := range []string{"_rels/.rels", "word/_rels/document.xml.rels", "word/document.xml", "word/styles.xml", "docProps/core.xml", "docProps/app.xml"} {
		if parts[n] == "" {
			t.Errorf("no part %s", n)
		}
	}
	doc := parts["word/document.xml"]
	if n := strings.Count(doc, "<w:tbl>"); n != 2 {
		t.Errorf("tables: %d, want 2 (page 3 has nothing)", n)
	}
	// header row + 3 rows on page 1, header row + 1 row on page 2
	if n := strings.Count(doc, "<w:tr>"); n != 6 {
		t.Errorf("rows: %d, want 6", n)
	}
	if n := strings.Count(doc, "<w:tblHeader/>"); n != 2 {
		t.Errorf("header rows: %d", n)
	}
	paras := xmlTexts(t, doc, "p")
	want := []string{"Страница 1", "Оригинал · немецкий", "Перевод · русский", "Erster Absatz.", "Первый абзац.",
		"Zweiter Absatz\nmit Zeilenumbruch.", "Второй абзац\nс переносом строки.", "Formel $E = mc^2$ und <Tag>.",
		"Формула $E = mc^2$ и <тег>.", "", "Страница 2", "Оригинал · немецкий", "Перевод · русский", "Ein Teil.",
		"Zwei Absätze.", "Часть целиком: два абзаца в одной ячейке.", ""}
	if strings.Join(paras, "|") != strings.Join(want, "|") {
		t.Errorf("paragraphs:\n%q\nwant\n%q", paras, want)
	}
	if !strings.Contains(doc, `<w:lang w:val="de-DE"/>`) || !strings.Contains(doc, `<w:lang w:val="ru-RU"/>`) {
		t.Error("the languages of the paragraphs")
	}
	if !strings.Contains(parts["docProps/core.xml"], "<dc:title>Bericht &lt;1&gt; &amp; Co.</dc:title>") ||
		!strings.Contains(parts["docProps/core.xml"], "2026-12-02T10:30:00Z") {
		t.Errorf("core properties: %s", parts["docProps/core.xml"])
	}
	if !strings.Contains(parts["docProps/app.xml"], "Ttranslator "+appVersion) {
		t.Error("the application in app.xml")
	}
}

func TestDocxTranslationOnly(t *testing.T) {
	req := exportSample("docx", false)
	req.Pages = append(req.Pages, exportPage{Title: "Страница 4", SrcLang: "de", TgtLang: "ru", Rows: []exportRow{{Src: "Nur Original."}}})
	data, _, err := docExport(req, exportNow)
	if err != nil {
		t.Fatal(err)
	}
	parts, _ := unzipParts(t, data)
	doc := parts["word/document.xml"]
	if strings.Contains(doc, "<w:tbl>") || strings.Contains(doc, "Erster") || strings.Contains(doc, "Страница 4") {
		t.Error("without the original: no table, no original, no page without a translation")
	}
	paras := xmlTexts(t, doc, "p")
	want := []string{"Страница 1", "Первый абзац.", "Второй абзац\nс переносом строки.", "Формула $E = mc^2$ и <тег>.",
		"Страница 2", "Часть целиком: два абзаца в одной ячейке."}
	if strings.Join(paras, "|") != strings.Join(want, "|") {
		t.Errorf("paragraphs:\n%q\nwant\n%q", paras, want)
	}
	if n := strings.Count(doc, `<w:pStyle w:val="Heading1"/>`); n != 2 {
		t.Errorf("headings: %d", n)
	}
}

func TestDocxRightToLeftAndScripts(t *testing.T) {
	req := &exportRequest{Format: "docx", WithSrc: true, Pages: []exportPage{
		{SrcLang: "zh", TgtLang: "ar", Rows: []exportRow{{Src: "你好。", Tgt: "مرحبا."}}},
		{SrcLang: "hi", TgtLang: "la", Rows: []exportRow{{Src: "नमस्ते।", Tgt: "Salve."}}},
	}}
	data, _, err := docExport(req, exportNow)
	if err != nil {
		t.Fatal(err)
	}
	parts, _ := unzipParts(t, data)
	doc := parts["word/document.xml"]
	for _, s := range []string{`<w:lang w:eastAsia="zh-CN"/>`, `<w:pPr><w:pStyle w:val="TtCell"/><w:bidi/></w:pPr>`,
		`<w:rtl/><w:lang w:bidi="ar-SA"/>`, `<w:lang w:bidi="hi-IN"/>`, `<w:lang w:val="la"/>`} {
		if !strings.Contains(doc, s) {
			t.Errorf("no %s", s)
		}
	}
	if strings.Contains(doc, "Heading1") || strings.Count(doc, "<w:tblHeader/>") != 0 {
		t.Error("no titles and no header: none were given")
	}
}

func TestOdtWithOriginal(t *testing.T) {
	data, ctype, err := docExport(exportSample("odt", true), exportNow)
	if err != nil || ctype != mimeOdt {
		t.Fatalf("docExport: %v %q", err, ctype)
	}
	// «mimetype» first, stored, no extra field: the type is readable at offset 38
	if string(data[30:38]) != "mimetype" || string(data[38:38+len(mimeOdt)]) != mimeOdt ||
		binary.LittleEndian.Uint16(data[8:]) != 0 || binary.LittleEndian.Uint16(data[28:]) != 0 ||
		binary.LittleEndian.Uint16(data[6:])&8 != 0 {
		t.Fatalf("the start of the file: % x", data[:40])
	}
	parts, files := unzipParts(t, data)
	if files[0].Name != "mimetype" || files[0].Method != zip.Store {
		t.Error("mimetype: first and stored")
	}
	for _, n := range []string{"META-INF/manifest.xml", "content.xml", "styles.xml", "meta.xml"} {
		if parts[n] == "" {
			t.Errorf("no part %s", n)
		}
	}
	c := parts["content.xml"]
	if n := strings.Count(c, "<table:table "); n != 2 {
		t.Errorf("tables: %d", n)
	}
	if n := strings.Count(c, "<table:table-row>"); n != 6 {
		t.Errorf("rows: %d", n)
	}
	if !strings.Contains(c, `table:name="Page1"`) || !strings.Contains(c, `table:name="Page2"`) {
		t.Error("table names")
	}
	var paras []string
	for _, el := range regexp.MustCompile(`<text:(?:p|h) [^>]*>.*?</text:(?:p|h)>`).FindAllString(c, -1) {
		paras = append(paras, xmlTexts(t, el, regexp.MustCompile(`^<text:(\w)`).FindStringSubmatch(el)[1])...)
	}
	want := []string{"Страница 1", "Оригинал · немецкий", "Перевод · русский", "Erster Absatz.", "Первый абзац.",
		"Zweiter Absatz\nmit Zeilenumbruch.", "Второй абзац\nс переносом строки.", "Formel $E = mc^2$ und <Tag>.",
		"Формула $E = mc^2$ и <тег>.", "Страница 2", "Оригинал · немецкий", "Перевод · русский", "Ein Teil.",
		"Zwei Absätze.", "Часть целиком: два абзаца в одной ячейке."}
	if strings.Join(paras, "|") != strings.Join(want, "|") {
		t.Errorf("paragraphs:\n%q\nwant\n%q", paras, want)
	}
	for _, s := range []string{`style:name="C_de"`, `style:name="C_ru"`, `fo:language="de" fo:country="DE"`,
		`<text:p text:style-name="C_de">Erster Absatz.</text:p>`} {
		if !strings.Contains(c, s) {
			t.Errorf("no %s", s)
		}
	}
	if !strings.Contains(parts["meta.xml"], "<dc:title>Bericht &lt;1&gt; &amp; Co.</dc:title>") {
		t.Error("the title in meta.xml")
	}
	if !strings.Contains(parts["styles.xml"], `fo:page-width="21cm"`) {
		t.Error("A4")
	}
}

func TestOdtTranslationOnlyAndScripts(t *testing.T) {
	req := &exportRequest{Format: "odt", Pages: []exportPage{
		{TgtLang: "ar", Rows: []exportRow{{Tgt: "مرحبا.\n\nسطر ثان."}}},
		{TgtLang: "ja", Rows: []exportRow{{Tgt: "こんにちは。"}}},
		{TgtLang: "xx", Rows: []exportRow{{Tgt: "Unknown language."}}},
	}}
	data, _, err := docExport(req, exportNow)
	if err != nil {
		t.Fatal(err)
	}
	parts, _ := unzipParts(t, data)
	c := parts["content.xml"]
	for _, s := range []string{`<style:paragraph-properties fo:text-align="end" style:justify-single-word="false" style:writing-mode="rl-tb"/><style:text-properties style:language-complex="ar" style:country-complex="SA"/>`,
		`style:language-asian="ja" style:country-asian="JP"`, `<text:p text:style-name="P_ar">مرحبا.</text:p>`,
		`<text:p text:style-name="P_ar">سطر ثان.</text:p>`, `<text:p text:style-name="Standard">Unknown language.</text:p>`} {
		if !strings.Contains(c, s) {
			t.Errorf("no %s", s)
		}
	}
	if strings.Contains(c, "<table:table ") || strings.Contains(c, "<text:h") {
		t.Error("no table, no headings")
	}
}

func TestOdtSpaces(t *testing.T) {
	cases := map[string]string{
		"a b":      "a b",
		"a  b":     `a <text:s/>b`,
		"a    b":   `a <text:s text:c="3"/>b`,
		" a":       `<text:s/>a`,
		"a\tb  c":  `a<text:tab/>b <text:s/>c`,
		"a\t  b":   `a<text:tab/><text:s text:c="2"/>b`,
		"x\n y":    `x<text:line-break/><text:s/>y`,
		"<&>\"'":   `&lt;&amp;&gt;&quot;&apos;`,
		"конец  .": `конец <text:s/>.`,
	}
	for in, want := range cases {
		if got := odtText(in); got != want {
			t.Errorf("odtText(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExportCleaning(t *testing.T) {
	if got := cleanBlock("  a\r\nb\x00c\x1b d  "); got != "a\nbc\n\nd" {
		t.Errorf("cleanBlock: %q", got)
	}
	if got := paragraphs("one\n \ntwo\nlines\n\n\n three "); strings.Join(got, "|") != "one|two\nlines|three" {
		t.Errorf("paragraphs: %q", got)
	}
	if _, _, err := docExport(&exportRequest{Format: "docx", Pages: []exportPage{{Rows: []exportRow{{Src: "only"}}}}}, exportNow); err == nil {
		t.Error("nothing to save without a translation: an error")
	}
	if _, _, err := docExport(&exportRequest{Format: "pdf", Pages: []exportPage{{Rows: []exportRow{{Tgt: "x"}}}}}, exportNow); err == nil {
		t.Error("an unknown format: an error")
	}
}

// The original, then the translation, page by page (the author's request of 07.12.2026): each part after its label,
// the paragraphs in their languages; a page without a translation — the original alone; the old with_src still means
// the table.
func TestDocxPagesLayout(t *testing.T) {
	req := exportSample("docx", false)
	req.Layout = "pages"
	req.Pages = append(req.Pages, exportPage{Title: "Страница 4", SrcLang: "de", TgtLang: "ru", Rows: []exportRow{{Src: "Nur Original."}}})
	data, _, err := docExport(req, exportNow)
	if err != nil {
		t.Fatal(err)
	}
	parts, _ := unzipParts(t, data)
	doc := parts["word/document.xml"]
	if strings.Contains(doc, "<w:tbl>") {
		t.Error("no table")
	}
	paras := xmlTexts(t, doc, "p")
	want := []string{"Страница 1", "Оригинал · немецкий", "Erster Absatz.", "Zweiter Absatz\nmit Zeilenumbruch.", "Formel $E = mc^2$ und <Tag>.",
		"Перевод · русский", "Первый абзац.", "Второй абзац\nс переносом строки.", "Формула $E = mc^2$ и <тег>.",
		"Страница 2", "Оригинал · немецкий", "Ein Teil.", "Zwei Absätze.", "Перевод · русский", "Часть целиком: два абзаца в одной ячейке.",
		"Страница 4", "Оригинал · немецкий", "Nur Original."}
	if strings.Join(paras, "|") != strings.Join(want, "|") {
		t.Errorf("paragraphs:\n%q\nwant\n%q", paras, want)
	}
	if n := strings.Count(doc, `<w:pStyle w:val="TtLabel"/>`); n != 5 {
		t.Errorf("labels: %d", n)
	}
	for _, x := range []string{`<w:lang w:val="de-DE"/></w:rPr><w:t xml:space="preserve">Erster Absatz.`,
		`<w:lang w:val="ru-RU"/></w:rPr><w:t xml:space="preserve">Первый абзац.`, `w:styleId="TtLabel"`} {
		if !strings.Contains(doc+parts["word/styles.xml"], x) {
			t.Errorf("no %s", x)
		}
	}
	// without labels (no header): the texts alone
	req = exportSample("docx", false)
	req.Layout, req.Head = "pages", nil
	data, _, _ = docExport(req, exportNow)
	parts, _ = unzipParts(t, data)
	if strings.Contains(parts["word/document.xml"], "TtLabel") || !strings.Contains(parts["word/document.xml"], "Erster Absatz.") {
		t.Error("pages without labels")
	}
	// the old request: with_src without a layout — the table
	data, _, _ = docExport(exportSample("docx", true), exportNow)
	parts, _ = unzipParts(t, data)
	if !strings.Contains(parts["word/document.xml"], "<w:tbl>") {
		t.Error("with_src: the table")
	}
}

// The text of the pages alone (the same request): no translation; a page without a text is skipped.
func TestDocxSourceLayout(t *testing.T) {
	req := exportSample("docx", false)
	req.Layout = "source"
	req.Pages = append(req.Pages, exportPage{Title: "Страница 4", SrcLang: "de", TgtLang: "ru", Rows: []exportRow{{Tgt: "Только перевод."}}})
	data, _, err := docExport(req, exportNow)
	if err != nil {
		t.Fatal(err)
	}
	parts, _ := unzipParts(t, data)
	doc := parts["word/document.xml"]
	paras := xmlTexts(t, doc, "p")
	want := []string{"Страница 1", "Erster Absatz.", "Zweiter Absatz\nmit Zeilenumbruch.", "Formel $E = mc^2$ und <Tag>.",
		"Страница 2", "Ein Teil.", "Zwei Absätze."}
	if strings.Join(paras, "|") != strings.Join(want, "|") {
		t.Errorf("paragraphs:\n%q\nwant\n%q", paras, want)
	}
	if strings.Contains(doc, "ru-RU") || !strings.Contains(doc, "de-DE") {
		t.Error("the language of the text: German only")
	}
	req.Pages = []exportPage{{Rows: []exportRow{{Tgt: "Только перевод."}}}}
	if _, _, err := docExport(req, exportNow); err == nil {
		t.Error("no text: nothing to save")
	}
	req.Layout = "both"
	if _, _, err := docExport(exportSample("docx", false), exportNow); err != nil {
		t.Error(err)
	}
	if _, _, err := docExport(req, exportNow); err == nil || err.Error() != "unknown layout" {
		t.Errorf("an unknown layout: %v", err)
	}
}

func TestOdtPagesAndSourceLayouts(t *testing.T) {
	req := exportSample("odt", false)
	req.Layout = "pages"
	data, _, err := docExport(req, exportNow)
	if err != nil {
		t.Fatal(err)
	}
	parts, _ := unzipParts(t, data)
	c := parts["content.xml"]
	paras := xmlTexts(t, c, "p")
	want := []string{"Оригинал · немецкий", "Erster Absatz.", "Zweiter Absatz\nmit Zeilenumbruch.", "Formel $E = mc^2$ und <Tag>.",
		"Перевод · русский", "Первый абзац.", "Второй абзац\nс переносом строки.", "Формула $E = mc^2$ и <тег>.",
		"Оригинал · немецкий", "Ein Teil.", "Zwei Absätze.", "Перевод · русский", "Часть целиком: два абзаца в одной ячейке."}
	if strings.Join(paras, "|") != strings.Join(want, "|") {
		t.Errorf("paragraphs:\n%q\nwant\n%q", paras, want)
	}
	for _, x := range []string{`<text:p text:style-name="Tt_Label">Оригинал · немецкий</text:p>`, `<text:p text:style-name="P_de">Erster Absatz.</text:p>`,
		`<text:p text:style-name="P_ru">Первый абзац.</text:p>`, `style:name="Tt_Label"`, `fo:keep-with-next="always"`} {
		if !strings.Contains(c, x) {
			t.Errorf("no %s", x)
		}
	}
	if strings.Count(c, `<text:h `) != 2 || strings.Contains(c, "<table:table ") {
		t.Error("two headings, no table")
	}
	req = exportSample("odt", false)
	req.Layout = "source"
	data, _, _ = docExport(req, exportNow)
	parts, _ = unzipParts(t, data)
	c = parts["content.xml"]
	if !strings.Contains(c, `<text:p text:style-name="P_de">Erster Absatz.</text:p>`) || strings.Contains(c, "Первый абзац.") || strings.Contains(c, "P_ru") {
		t.Error("source: the German text alone, with its language")
	}
}

func TestDocExportRoute(t *testing.T) {
	a := &App{}
	mux := http.NewServeMux()
	a.docExportRoutes(mux)
	body, _ := json.Marshal(exportSample("odt", false))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/docexport", bytes.NewReader(body)))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != mimeOdt || !bytes.HasPrefix(rec.Body.Bytes(), []byte("PK")) {
		t.Fatalf("POST: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/docexport", nil))
	if rec.Code != 405 {
		t.Errorf("GET: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/docexport", strings.NewReader("{not json")))
	if rec.Code != 400 {
		t.Errorf("bad JSON: %d", rec.Code)
	}
}
