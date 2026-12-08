# 1.3 (the author's choice of 18.11.2026: pictures and scans first): a document — a picture, a PDF or a text file —
# with the text of each page and its translation side by side (the «Файл» button).
#   - the PDF.js files are served with JavaScript and WebAssembly types;
#   - a picture (PNG): one page; «Распознать» asks to download the picture file of the model (from the mirror; where
#     from, where to, which file) — then the engine restarts with it (here a stand-in: TDOC_TEST_VISION, the engine is
#     not given the file) and the page goes to the model as a JPEG with the transcription request (temperature 0);
#   - «Перевести»: by paragraphs (two parts for a long page), the same translation request as the main window;
#     a changed text makes the translation out of date; «Сохранить .txt» (with the original); a long paragraph
#     translated in parts stays one paragraph (1.5);
#   - a PDF of two pages: the text page is read by PDF.js (no model), the scan page by the model; small pictures of
#     the pages; a PDF made of a photo; a text file in UTF-8 and one in Windows-1251; a picture pasted (Ctrl+V) and a
#     file dropped into the window;
#   - «Стоп» while the real engine translates; the model menu shows the picture file (✓ while in use); deleting it —
#     the engine restarts without it, and «Распознать» asks again;
#   - the second test model has a broken picture file that the real engine is given: it cannot load it and stops —
#     the launcher starts it again without the file, the window says so (with the engine's words) and translates;
#   - 1.5: «Распознать и перевести всё» — page by page, recognized and then translated at once;
#   - 1.5: «Сохранить» with the format menu ▾ (.docx, .odt, .txt; the choice is remembered): the launcher writes .docx
#     and .odt (/api/docexport) — with the original a table in two columns, paragraph by paragraph; what to save is
#     chosen in the list next to it (the author's request of 07.12.2026): the translation only, the original and the
#     translation as a table or page by page (each after its label), or the text of the pages alone;
#   - 1.5 (the author's request of 07.12.2026): each page has the buttons of the top for itself — «Распознать и
#     перевести», «Распознать», «Перевести», «Сохранить .txt» with ▾ and «что сохранить» (shared with the top);
#   - 1.5 (the author's decision of 07.12.2026): a PDF or DjVu page with a text layer — «Распознать моделью»; the
#     checkbox «распознавать и страницы с текстом» makes «Распознать» read such pages too (not those corrected by hand);
#   - 1.5: pictures inside a DOCX are pages of their own after theirs;
#   - 1.5: DjVu (djvu-rs, the files of source/tests/fixtures): a page with a text layer — its text (paragraphs by the
#     layer's separators, or by indents and gaps when it has lines only), scans — pictures for the model; a DjVu split
#     into several files and a damaged one — what is wrong.
# Usage: e2e_files.py <work> <ui_url> <root>   (the launcher runs with TDOC_TEST_VISION, see run_all.sh)
import sys, json, os, io, re, time, base64, hashlib, struct, zlib, zipfile, urllib.request
from playwright.sync_api import sync_playwright
from PIL import Image, ImageDraw
W, URL, ROOT = sys.argv[1], sys.argv[2].rstrip('/'), sys.argv[3]
shots = os.path.join(W, 'shots', 'files'); os.makedirs(shots, exist_ok=True)
fx = os.path.join(W, 'files-fixtures'); os.makedirs(fx, exist_ok=True)
FIXT = os.path.join(os.path.dirname(os.path.abspath(__file__)), 'fixtures')   # DjVu files (make_djvu.py)
res = []
def ok(c, m): res.append(('OK  ' if c else 'FAIL') + ' ' + m); print(res[-1], flush=True)
def get(path):
    with urllib.request.urlopen(URL + path, timeout=10) as r: return r.status, r.headers.get('Content-Type', ''), r.read()
def state(): return json.loads(get('/api/state')[2])
def api(method, path, body=None):
    req = urllib.request.Request(URL + path, method=method, data=json.dumps(body).encode() if body is not None else None,
                                 headers={'Content-Type': 'application/json', 'Origin': URL})
    try:
        with urllib.request.urlopen(req, timeout=10) as r: return r.status, json.loads(r.read() or b'{}')
    except urllib.error.HTTPError as e: return e.code, {}

# ---------------------------------------------------------------- fixtures
def page_png(path, lines, size=(900, 1200)):
    im = Image.new('RGB', size, 'white'); d = ImageDraw.Draw(im)
    for i, l in enumerate(lines): d.text((60, 80 + 40 * i), l, fill='black')
    im.save(path)
    return im
png = os.path.join(fx, 'scan.png')
im = page_png(png, ['A scanned page', 'with two lines of text'])
jpg = io.BytesIO(); im.convert('RGB').save(jpg, 'JPEG', quality=80); jpg = jpg.getvalue()
photo_pdf = os.path.join(fx, 'photo.pdf')
Image.open(png).convert('RGB').save(photo_pdf)   # a PDF that is only a picture — as a scanner makes it

def two_page_pdf(path):
    # page 1: real text (Helvetica, two paragraphs); page 2: a JPEG picture only (a scan)
    text = ('BT /F1 14 Tf 72 720 Td 18 TL (The first paragraph of the text page) Tj T* (continues on this line.) Tj '
            '0 -40 Td (A second paragraph after a gap.) Tj ET')
    objs = [b'<< /Type /Catalog /Pages 2 0 R >>',
            b'<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>',
            b'<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 6 0 R >>',
            b'<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /XObject << /Im1 7 0 R >> >> /Contents 8 0 R >>',
            b'<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>',
            b'<< /Length %d >>\nstream\n' % len(text) + text.encode() + b'\nendstream',
            b'<< /Type /XObject /Subtype /Image /Width 900 /Height 1200 /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length %d >>\nstream\n' % len(jpg) + jpg + b'\nendstream',
            None]
    draw = b'q 612 0 0 792 0 0 cm /Im1 Do Q'
    objs[7] = b'<< /Length %d >>\nstream\n' % len(draw) + draw + b'\nendstream'
    out = b'%PDF-1.4\n'
    offs = []
    for i, o in enumerate(objs):
        offs.append(len(out)); out += b'%d 0 obj\n' % (i + 1) + o + b'\nendobj\n'
    x = len(out)
    out += b'xref\n0 %d\n0000000000 65535 f \n' % (len(objs) + 1) + b''.join(b'%010d 00000 n \n' % o for o in offs)
    out += b'trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n' % (len(objs) + 1, x)
    open(path, 'wb').write(out)
mixed_pdf = os.path.join(fx, 'mixed.pdf'); two_page_pdf(mixed_pdf)

def long_pdf(path, pages):
    # 1.5 (08.12.2026): a book — every page has a text layer of about 2 000 characters (25 lines), like a DjVu book
    lines = ['Line %%2d of page %%d: the quick brown fox jumps over the lazy dog, and the text goes on%s.' % (' and on' * 2)]
    objs = [b'<< /Type /Catalog /Pages 2 0 R >>',
            b'<< /Type /Pages /Kids [' + b' '.join(b'%d 0 R' % (4 + 2 * i) for i in range(pages)) + b'] /Count %d >>' % pages,
            b'<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>']
    for i in range(pages):
        text = 'BT /F1 9 Tf 40 760 Td 12 TL ' + ' '.join('(%s) Tj T*' % (lines[0] % (j + 1, i + 1)) for j in range(25)) + ' ET'
        z = zlib.compress(text.encode())
        objs.append(b'<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>' % (5 + 2 * i))
        objs.append(b'<< /Length %d /Filter /FlateDecode >>\nstream\n' % len(z) + z + b'\nendstream')
    out = b'%PDF-1.4\n'
    offs = []
    for i, o in enumerate(objs):
        offs.append(len(out)); out += b'%d 0 obj\n' % (i + 1) + o + b'\nendobj\n'
    x = len(out)
    out += b'xref\n0 %d\n0000000000 65535 f \n' % (len(objs) + 1) + b''.join(b'%010d 00000 n \n' % o for o in offs)
    out += b'trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n' % (len(objs) + 1, x)
    open(path, 'wb').write(out)
book_pdf = os.path.join(fx, 'long.pdf'); long_pdf(book_pdf, 520)
txt8 = os.path.join(fx, 'заметка.txt')
open(txt8, 'w', encoding='utf-8').write('Первый абзац текстового файла.\nОн продолжается на второй строке.\n\nВторой абзац.\n')
txt1251 = os.path.join(fx, 'old-1251.txt')
open(txt1251, 'wb').write('Старый текст в кодировке Windows-1251: ёлка, щука, Москва.'.encode('cp1251'))
# 1.3: a Word document (two pages of its last layout, a formula, a table, a numbered list, a footnote) and the same in ODT
import zipfile
W = ('xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" '
     'xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"')
docx = os.path.join(fx, 'статья.docx')
with zipfile.ZipFile(docx, 'w', zipfile.ZIP_DEFLATED) as z:
    z.writestr('[Content_Types].xml', '<Types/>')
    z.writestr('word/document.xml', '<w:document ' + W + '><w:body>'
        '<w:p><w:r><w:t>Введение</w:t></w:r></w:p>'
        '<w:p><w:r><w:t xml:space="preserve">Энергия частицы равна </w:t></w:r><m:oMath><m:sSup><m:e><m:r><m:t>m</m:t></m:r></m:e>'
        '<m:sup><m:r><m:t>2</m:t></m:r></m:sup></m:sSup></m:oMath><w:r><w:t>.</w:t></w:r><w:r><w:footnoteReference w:id="1"/></w:r></w:p>'
        '<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>Первый пункт</w:t></w:r></w:p>'
        '<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>Второй пункт</w:t></w:r></w:p>'
        '<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Величина</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Значение</w:t></w:r></w:p></w:tc></w:tr></w:tbl>'
        '<w:p><w:r><w:lastRenderedPageBreak/><w:t>Вторая страница статьи.</w:t></w:r></w:p></w:body></w:document>')
    z.writestr('word/numbering.xml', '<w:numbering ' + W + '><w:abstractNum w:abstractNumId="0"><w:lvl w:ilvl="0"><w:start w:val="1"/>'
        '<w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl></w:abstractNum><w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num></w:numbering>')
    z.writestr('word/footnotes.xml', '<w:footnotes ' + W + '><w:footnote w:id="1"><w:p><w:r><w:t>Сноска из Word.</w:t></w:r></w:p></w:footnote></w:footnotes>')
# 1.5: a Word document with pictures — a scan inside the first page, an icon, an old WMF formula, a page of only a picture
def png_bytes(w, h, text=''):
    im = Image.new('RGB', (w, h), 'white'); d = ImageDraw.Draw(im)
    if text: d.text((20, 20), text, fill='black')
    b = io.BytesIO(); im.save(b, 'PNG'); return b.getvalue()
docx_img = os.path.join(fx, 'сканы.docx')
RNS = ('xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" '
       'xmlns:v="urn:schemas-microsoft-com:vml"')
BLIP = lambda rid: '<w:r><w:drawing><a:graphic><a:graphicData><a:blip r:embed="' + rid + '"/></a:graphicData></a:graphic></w:drawing></w:r>'
with zipfile.ZipFile(docx_img, 'w', zipfile.ZIP_DEFLATED) as z:
    z.writestr('[Content_Types].xml', '<Types/>')
    z.writestr('word/document.xml', '<w:document ' + W + ' ' + RNS + '><w:body>'
        '<w:p><w:r><w:t>Текст перед сканом.</w:t></w:r></w:p>'
        '<w:p>' + BLIP('rId1') + BLIP('rId2') + '</w:p>'
        '<w:p><w:r><w:t>Текст после скана.</w:t></w:r><w:r><w:object><v:shape><v:imagedata r:id="rId3"/></v:shape></w:object></w:r>'
        '<w:r><w:br w:type="page"/></w:r></w:p>'
        '<w:p>' + BLIP('rId4') + '<w:r><w:br w:type="page"/></w:r></w:p>'
        '<w:p><w:r><w:t>Последняя страница.</w:t></w:r></w:p></w:body></w:document>')
    z.writestr('word/_rels/document.xml.rels', '<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
        '<Relationship Id="rId1" Type="image" Target="media/scan1.png"/><Relationship Id="rId2" Type="image" Target="media/icon.png"/>'
        '<Relationship Id="rId3" Type="image" Target="media/formula.wmf"/><Relationship Id="rId4" Type="image" Target="media/scan2.png"/></Relationships>')
    z.writestr('word/media/scan1.png', png_bytes(800, 600, 'Scan one')); z.writestr('word/media/icon.png', png_bytes(20, 20))
    z.writestr('word/media/formula.wmf', b'\xd7\xcd\xc6\x9a\x00\x00 wmf'); z.writestr('word/media/scan2.png', png_bytes(600, 800, 'Scan two'))
odt = os.path.join(fx, 'заметки.odt')
with zipfile.ZipFile(odt, 'w', zipfile.ZIP_DEFLATED) as z:
    z.writestr('mimetype', 'application/vnd.oasis.opendocument.text', compress_type=zipfile.ZIP_STORED)
    z.writestr('content.xml', '<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" '
        'xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"><office:body><office:text>'
        '<text:h text:outline-level="1">Заметки</text:h><text:p>Абзац из LibreOffice.</text:p></office:text></office:body></office:document-content>')
olddoc = os.path.join(fx, 'старый.doc')
open(olddoc, 'wb').write(b'\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1' + b'\0' * 500)

OCR = ('Отсканированная страница: первый абзац текста, который модель прочитала с картинки.\n\n'
       + 'Второй абзац — длинный. ' + 'Это предложение повторяется, чтобы страница не поместилась в один кусок перевода. ' * 14
       + '\n\nТретий абзац с формулой $E = mc^2$.')
calls = []
def sse(text):
    words = text.split(' ')
    body = ''.join('data: ' + json.dumps({'choices': [{'delta': {'content': (w if i == 0 else ' ' + w)}}]}) + '\n\n' for i, w in enumerate(words))
    body += 'data: ' + json.dumps({'choices': [{'delta': {}, 'finish_reason': 'stop'}],
                                   'timings': {'prompt_n': 1130, 'prompt_ms': 9000, 'predicted_n': 300, 'predicted_ms': 21000, 'predicted_per_second': 14.3}}) + '\n\ndata: [DONE]\n\n'
    return body
hold = {'on': False, 'img': False, 'routes': []}
def reply(route):
    body = json.loads(route.request.post_data)
    calls.append(body)
    content = body['messages'][0]['content']
    if isinstance(content, list):   # a page as a picture
        if hold['img']:             # the model «looks at the page» until the test lets it go
            hold['routes'].append(route); return
        route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse(OCR)); return
    if hold['on']:                  # the model «thinks»: no answer until the test lets it go
        hold['routes'].append(route); return
    src = content.split('\n\n')[-1]
    route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse('EN[' + str(len(src)) + '] ' + src[:30]))

# ---------------------------------------------------------------- the PDF.js files
st, ct, b = get('/pdfjs/pdf.min.mjs')
ok(st == 200 and ct.startswith('text/javascript') and b'GlobalWorkerOptions' in b, 'pdf.min.mjs: %s %s, %d bytes' % (st, ct, len(b)))
st, ct, b = get('/pdfjs/pdf.worker.min.mjs')
ok(st == 200 and ct.startswith('text/javascript') and len(b) > 500000, 'pdf.worker.min.mjs: %s %s' % (st, ct))
st, ct, b = get('/pdfjs/wasm/jbig2.wasm')
ok(st == 200 and ct == 'application/wasm' and b[:4] == b'\0asm', 'jbig2.wasm: %s %s' % (st, ct))
st, ct, b = get('/djvu/djvu_rs.js')
ok(st == 200 and ct.startswith('text/javascript') and b'wasmSimd128Supported' in b, 'djvu/djvu_rs.js: %s %s' % (st, ct))
for v in ('scalar', 'simd128'):
    st, ct, b = get('/djvu/%s/djvu_rs_bg.wasm' % v)
    ok(st == 200 and ct == 'application/wasm' and b[:4] == b'\0asm' and len(b) > 400000, 'djvu/%s/djvu_rs_bg.wasm: %s %s, %d bytes' % (v, st, ct, len(b)))
s0 = state()
v0 = s0.get('vision') or {}
ok(v0.get('current') == 'mm-test' and not v0.get('loaded') and not v0.get('on') and v0['files'][0]['present'] is False and v0.get('tokens') == 1120,
   'the picture file of the test model: not downloaded, not in use: %s' % {k: v0.get(k) for k in ('current', 'on', 'loaded')})

def wait(fn, timeout=30):
    # page.wait_for_timeout, not time.sleep: the canned replies (page.route) are answered only while Playwright runs
    t0 = time.time()
    while time.time() - t0 < timeout:
        try:
            if fn(): return True
        except Exception: pass
        page.wait_for_timeout(250)
    return False

with sync_playwright() as pw:
    b = pw.chromium.launch()
    ctx = b.new_context(viewport={'width': 1280, 'height': 900}, locale='ru-RU', accept_downloads=True)
    ctx.add_init_script("try { sessionStorage.setItem('tdoc.window', '1'); sessionStorage.setItem('tdoc.welcome', 'done') } catch (e) {}")
    page = ctx.new_page(); errs = []
    page.on('pageerror', lambda e: errs.append(str(e)))
    page.route('**/v1/chat/completions', reply)
    page.goto(URL + '/'); page.wait_for_selector('body[data-model="ready"]', timeout=20000)
    page.evaluate('() => { window.showSaveFilePicker = undefined; }')   # «Сохранить .txt»: a download instead of the dialog
    ok(page.locator('#fileBtn').is_visible() and page.inner_text('#fileLabel') == 'Файл', 'the «Файл» button under the text field')

    # ================= a picture: one page, the model needs its picture file
    page.set_input_files('#fileInput', png)
    page.wait_for_selector('#docView:not([hidden]) .doc-page')
    ok(page.locator('.doc-page').count() == 1 and page.inner_text('#docName') == 'scan.png' and page.evaluate("document.body.classList.contains('doc-open')"),
       'the document view, full width, one page')
    ok(page.get_attribute('.doc-page .doc-img img', 'src').startswith('data:image/jpeg') and 'картинка' in page.inner_text('.doc-page .doc-meta'),
       'a small picture of the page; «картинка»')
    ok(page.is_visible('#docReadBtn') and 'ещё один файл' in page.inner_text('#docNote'), 'hint: the model needs one more file: ' + page.inner_text('#docNote'))
    page.screenshot(path=os.path.join(shots, '1-picture.png'))
    page.click('#docReadBtn')
    page.wait_for_selector('#docView .dl-confirm')
    cf = page.inner_text('#docView .dl-confirm')
    ok('Test · картинки и речь' in cf and 'http://127.0.0.1:18080/mmproj-test.gguf' in cf and 'mmproj-test.gguf' in cf and '0,6 ГБ' in cf,
       'asks first: where from, where to, which file: ' + cf.replace('\n', ' | ')[:200])
    page.screenshot(path=os.path.join(shots, '2-confirm.png'))
    page.locator('#docView .dl-confirm button.primary').click()
    ok(wait(lambda: any(isinstance(c['messages'][0]['content'], list) for c in calls), 60), 'downloaded, the engine restarted, the page went to the model')
    st1 = state()
    ok(st1['vision']['loaded'] and st1['vision']['on'] and st1['vision']['files'][0]['present'] and st1['engine_info']['vision'],
       'the engine reads pictures now: %s' % {k: st1['vision'].get(k) for k in ('on', 'loaded')})
    log = open(os.path.join(ROOT, 'data', 'logs', 'launcher.log'), encoding='utf-8', errors='replace').read()
    ok('picture file installed: mmproj-test.gguf' in log and 'engine restarts to read pictures' in log, 'the launcher log: installed, restarted')
    req = [c for c in calls if isinstance(c['messages'][0]['content'], list)][0]
    parts = req['messages'][0]['content']
    ok(parts[0]['type'] == 'image_url' and parts[0]['image_url']['url'].startswith('data:image/jpeg;base64,') and parts[1]['text'].startswith('Transcribe all the text in this picture')
       and req['temperature'] == 0 and req['top_k'] == 1 and req['max_tokens'] == 2600, 'the request: a JPEG and the transcription prompt, temperature 0, 2600 tokens')
    jpeg = base64.b64decode(parts[0]['image_url']['url'].split(',', 1)[1])
    pim = Image.open(io.BytesIO(jpeg))
    ok(max(pim.size) == 1200 and pim.format == 'JPEG', 'the picture as it is (not enlarged): %s' % (pim.size,))
    page.wait_for_function("document.querySelector('.doc-page .doc-src').value.startsWith('Отсканированная страница')")
    page.wait_for_selector('#docTransBtn:not([hidden])')
    ok(page.is_hidden('#docReadBtn'), '«Распознать» at the top is gone: no page is left without text')
    h = page.evaluate("document.querySelector('.doc-page .doc-src').offsetHeight")
    ok(h > 250, 'the text field of the page grows with the text (the whole page is seen): %d px' % h)
    meta = page.inner_text('.doc-page .doc-meta')
    ok('распознано за' in meta and 'картинка 9,0 с, текст 21,0 с' in meta and '1 293 знака' in meta.replace('\u00a0', ' '), 'the page meta: ' + meta)
    ok(page.input_value('.doc-page .doc-src').count('\n\n') == 2, 'three paragraphs in the text of the page')
    # the author's wish of 22.11.2026: under the text of the page too — 🔊 and «Копировать», as under the translation
    tools = page.locator('.doc-page').nth(0).locator('.doc-tools')
    scopy = tools.nth(0).locator('button.icon:not(.speak)')
    ok(tools.count() == 2 and tools.nth(0).locator('button.speak').get_attribute('data-lang') == 'ru' and scopy.get_attribute('title') == 'Копировать текст',
       'under the text of the page: 🔊 in the language of the text (ru) and «Копировать текст»')
    page.evaluate("() => { window.__copied = null; navigator.clipboard.writeText = async (x) => { window.__copied = x; }; }")
    scopy.click()
    ok(wait(lambda: page.evaluate('() => window.__copied') == page.input_value('.doc-page .doc-src'), 5) and 'on' in (scopy.get_attribute('class') or ''),
       '«Копировать текст»: the text of the page is copied, ✓ on the button')
    page.evaluate("() => { window.__spoke = null; window.__speakToggle = speakToggle; window.speakToggle = (b, host, text, lang) => { window.__spoke = { text, lang, host: host.className }; }; }")
    tools.nth(0).locator('button.speak').click()
    sp = page.evaluate('() => window.__spoke') or {}
    page.select_option('#srcSel', 'de')
    lang_de = tools.nth(0).locator('button.speak').get_attribute('data-lang')
    page.select_option('#srcSel', 'auto')
    page.evaluate('() => { window.speakToggle = window.__speakToggle; }')
    ok(sp.get('lang') == 'ru' and (sp.get('text') or '').startswith('Отсканированная страница') and 'doc-src' in (sp.get('host') or '')
       and lang_de == 'de' and tools.nth(0).locator('button.speak').get_attribute('data-lang') == 'ru',
       '🔊 under the text reads the text of the page in its language; it follows the language chosen at the top (%s, de → %s)' % (sp.get('lang'), lang_de))
    page.screenshot(path=os.path.join(shots, '3-recognized.png'))

    # ================= translation by parts; an edit makes it out of date; save
    calls.clear()
    page.click('#docTransBtn')
    page.wait_for_function("document.querySelector('.doc-page .doc-tgt').textContent.startsWith('EN[')")
    page.wait_for_selector('#docTransBtn:not([hidden])')
    tr = [c for c in calls if isinstance(c['messages'][0]['content'], str)]
    nchunks = page.evaluate("docChunks(DOC.pages[0].src).length")
    ok(nchunks >= 3 and len(tr) == nchunks and all('into English' in c['messages'][0]['content'] for c in tr),
       'by parts, with the translation prompt of the main window: %d requests, %d parts' % (len(tr), nchunks))
    ok(all(len(c['messages'][0]['content'].split('\n\n', 1)[1]) <= 900 + 200 for c in tr), 'parts of up to 900 characters')
    ok('{F1}' in tr[-1]['messages'][0]['content'] and '$E = mc^2$' not in tr[-1]['messages'][0]['content'], 'the formula goes to the model as a mark')
    tgt = page.inner_text('.doc-page .doc-tgt')
    ok(tgt.count('EN[') == nchunks and '\n\n' in tgt and 'переведено за' in page.inner_text('.doc-page .doc-meta'), 'the translation: all parts, joined; meta')
    parts = page.evaluate("docChunkParts(DOC.pages[0].src).map(c => c.cont)")
    ok(parts == [False, False, True, False] and tgt.count('\n\n') == 2,
       '1.5: the long second paragraph went in two parts and stays one paragraph of the translation: %s, %d breaks' % (parts, tgt.count('\n\n')))
    ok(page.locator('.doc-page').nth(0).locator('.doc-tools').nth(1).locator('button.speak').get_attribute('data-lang') == 'en'
       and page.locator('.doc-page').nth(0).locator('.doc-tools').nth(0).locator('button.speak').get_attribute('data-lang') == 'ru',
       '🔊 under the translation — English, under the text — still Russian')
    page.fill('.doc-page .doc-src', page.input_value('.doc-page .doc-src') + ' Ещё.')
    ok('перевод устарел' in page.inner_text('.doc-page .doc-meta'), 'an edit: the translation is out of date')
    opts = page.eval_on_selector_all('#docSaveWhat option', 'es => es.map(e => e.value + ":" + e.textContent)')
    ok(opts == ['tgt:только перевод', 'table:оригинал и перевод: таблица', 'pages:оригинал и перевод по страницам', 'src:только текст страниц']
       and page.input_value('#docSaveWhat') == 'tgt', '1.5: what to save — the list, the translation only at first: %s' % opts)
    page.select_option('#docSaveWhat', 'table')
    ok(page.evaluate("store.get('docSaveWhat')") == 'table', 'the choice is remembered')
    ok(page.inner_text('#docSaveBtn') == 'Сохранить .docx', '1.5: «Сохранить .docx» at first')
    page.click('#docSaveMore')
    page.wait_for_selector('#popMenu:not([hidden])')
    items = page.eval_on_selector_all('#popMenu .mi > span:first-child', 'es => es.map(e => e.textContent)')
    ok(items == ['Сохранить .docx', 'Сохранить .odt', 'Сохранить .txt'], 'the format menu ▾: %s' % items)
    with page.expect_download() as dl:
        page.locator('#popMenu .mi', has_text='Сохранить .txt').click()
    d = dl.value
    data = open(d.path(), 'rb').read().decode('utf-8-sig')
    ok(d.suggested_filename == 'scan (английский).txt' and data.startswith('Отсканированная страница') and 'EN[' in data and '\r\n' in data,
       'saved: %s, %d characters' % (d.suggested_filename, len(data)))

    # ================= a PDF: a text page (PDF.js, no model) and a scan page (the model)
    calls.clear()
    page.set_input_files('#fileInput', mixed_pdf)
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 2", timeout=20000)
    pg = page.locator('.doc-page')
    t1 = pg.nth(0).locator('.doc-src').input_value()
    ok(t1 == 'The first paragraph of the text page continues on this line.\n\nA second paragraph after a gap.', 'page 1: the text of the PDF, two paragraphs: %r' % t1)
    ok(pg.nth(0).locator('.doc-tools').nth(0).locator('button.speak').get_attribute('data-lang') == 'en', '🔊 under the English text of page 1 — English')
    ok('текст из PDF' in pg.nth(0).locator('.doc-meta').inner_text() and pg.nth(0).locator('.doc-page-head button', has_text='Распознать моделью').is_visible()
       and 'картинка' in pg.nth(1).locator('.doc-meta').inner_text() and pg.nth(1).locator('.doc-src').input_value() == '',
       'page 2: a scan, no text yet; page 1 (the text of the PDF) offers «Распознать моделью»')
    ok(page.is_visible('#docOcrLayerBox') and not page.is_checked('#docOcrLayer'), '1.5: the checkbox «распознавать и страницы с текстом» — there, off')
    ok(wait(lambda: page.evaluate("[...document.querySelectorAll('.doc-page .doc-img img')].every(i => (i.getAttribute('src') || '').startsWith('data:image/jpeg'))"), 20),
       'small pictures of both pages (PDF.js draws them)')
    ok(not calls, 'opening a PDF asks the model nothing')
    page.click('#docReadBtn')
    page.wait_for_function("document.querySelectorAll('.doc-page .doc-src')[1].value.startsWith('Отсканированная')", timeout=20000)
    page.wait_for_selector('#docTransBtn:not([hidden])')
    ocr = [c for c in calls if isinstance(c['messages'][0]['content'], list)]
    ok(len(ocr) == 1 and not page.locator('#docView .dl-confirm').count(), 'only the scan page went to the model (the file is there: no question)')
    pim = Image.open(io.BytesIO(base64.b64decode(ocr[0]['messages'][0]['content'][0]['image_url']['url'].split(',', 1)[1])))
    ok(max(pim.size) == 1600, 'the scan page drawn at 1600 pixels: %s' % (pim.size,))
    page.screenshot(path=os.path.join(shots, '4-pdf.png'), full_page=True)
    # «Стоп» while the model translates
    hold['on'] = True
    page.click('#docTransBtn')
    page.wait_for_selector('#docStopBtn:not([hidden])')
    ok(wait(lambda: hold['routes'], 10), 'a translation request is under way')
    c0 = page.inner_text('.doc-page.working .work-time')
    page.wait_for_timeout(2200)
    c1 = page.inner_text('.doc-page.working .work-time')
    ok(page.locator('.doc-page.working .work-spin').count() == 1 and 'Перевожу' in page.inner_text('.doc-page.working .doc-meta')
       and re.fullmatch(r'\d+:\d\d', c1 or '') and c1 > c0, 'the page at work: the purple spinner, «Перевожу», the clock goes (%s → %s)' % (c0, c1))
    page.click('#docStopBtn')
    page.wait_for_selector('#docTransBtn:not([hidden])', timeout=10000)
    ok(page.evaluate('() => docCtl === null') and page.is_hidden('#docStopBtn') and not page.locator('.doc-page.working').count()
       and not page.locator('#docPages .work-spin').count() and 'working' not in (page.get_attribute('#docStatus', 'class') or ''), '«Стоп»: stopped, the buttons are back, no spinner')
    hold['on'] = False
    for r in hold['routes']:
        try: r.abort()
        except Exception: pass
    # 1.5: the text layer is bad — the checkbox gives such pages to the model too («Распознать»)
    ok(page.is_hidden('#docReadBtn'), 'the scan is read: «Распознать» is hidden')
    page.check('#docOcrLayer')
    ok(page.is_visible('#docReadBtn') and page.evaluate('DOC.ocrLayer === true'), '1.5: with the checkbox «Распознать» is back — for the page with the text of the PDF')
    page.uncheck('#docOcrLayer')
    ok(page.is_hidden('#docReadBtn'), 'without it — hidden again')
    page.check('#docOcrLayer')
    calls.clear()
    page.click('#docReadBtn')
    page.wait_for_function("DOC.pages[0].from === 'ocr' && docCtl === null", timeout=20000)
    ocr = [c for c in calls if isinstance(c['messages'][0]['content'], list)]
    ok(len(ocr) == 1 and pg.nth(0).locator('.doc-src').input_value().startswith('Отсканированная') and 'распознано за' in pg.nth(0).locator('.doc-meta').inner_text()
       and pg.nth(0).locator('.doc-page-head button', has_text='Распознать заново').is_visible() and page.is_hidden('#docReadBtn')
       and pg.nth(1).locator('.doc-src').input_value().startswith('Отсканированная'),
       '«Распознать» with the checkbox: page 1 went to the model as a picture, its text replaced; page 2 not again: %d requests' % len(ocr))

    # ================= a PDF made of a photo; text files; paste and drop
    page.set_input_files('#fileInput', photo_pdf)
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 1 && document.querySelector('.doc-page .doc-meta').textContent.includes('картинка')", timeout=20000)
    ok(True, 'a PDF made of a photo: one scan page')
    # while the model looks at the picture, nothing on the screen changes for about a minute: the spinner and the clock
    hold['img'] = True; hold['routes'].clear()
    page.click('#docReadBtn')
    ok(wait(lambda: hold['routes'], 10), 'a picture request is under way')
    meta = page.inner_text('.doc-page .doc-meta')
    ok(page.locator('.doc-page.working .work-spin').is_visible() and 'Модель смотрит на страницу…' in meta and re.search(r'\d:\d\d', meta),
       'recognizing: the purple spinner, what the model does, the clock: ' + meta)
    page.wait_for_timeout(1200)
    page.screenshot(path=os.path.join(shots, '6-working.png'))
    page.click('#docStopBtn')
    page.wait_for_selector('#docReadBtn:not([hidden])', timeout=10000)
    ok(not page.locator('#docPages .work-spin').count(), '«Стоп»: the spinner is gone')
    hold['img'] = False
    for r in hold['routes']:
        try: r.abort()
        except Exception: pass
    hold['routes'].clear()
    # 1.5: «Распознать и перевести всё» — the page is recognized and then translated at once; the screen stays on
    # (Android: ttwKeepScreenOn); the status line shows the page and the total time; at the end the save button lights up
    page.evaluate("() => { window.__awake = []; window.ttwKeepScreenOn = (on) => window.__awake.push(on); }")
    ok(page.is_visible('#docAllBtn') and page.is_visible('#docReadBtn'), '«Распознать и перевести всё» is there for a document with a picture page')
    hold['img'] = True; calls.clear()
    page.click('#docAllBtn')
    ok(wait(lambda: hold['routes'], 10), '«Распознать и перевести всё»: the picture request is under way')
    page.wait_for_timeout(1300)
    st = page.inner_text('#docStatus')
    ok(re.fullmatch(r'Распознаю: страница 1 из 1 · 0:0[1-9]', st) and page.is_visible('#docStopBtn') and page.is_hidden('#docAllBtn'),
       'the status line: what, which page, the total time: ' + st)
    hold['img'] = False
    for r in hold['routes']:
        r.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse(OCR))
    hold['routes'].clear()
    ok(wait(lambda: page.inner_text('.doc-page .doc-tgt').startswith('EN['), 30), 'then the page is translated at once')
    page.wait_for_selector('#docTransBtn:not([hidden])')
    kinds = ['img' if isinstance(c['messages'][0]['content'], list) else 'text' for c in calls]
    ok(len(kinds) >= 2 and kinds[0] == 'img' and set(kinds[1:]) == {'text'}, 'the picture first, then its translation: %s' % kinds)
    ok('done' in (page.get_attribute('#docSaveBtn', 'class') or '') and page.is_hidden('#docAllBtn') and page.inner_text('#docStatus') == ''
       and page.evaluate('() => window.__awake') == [True, False],
       'at the end: the save button lights up, nothing left to do, the status line is empty; the screen was kept on and let go')
    page.evaluate("() => { delete window.ttwKeepScreenOn; }")
    page.set_input_files('#fileInput', txt8)
    page.wait_for_function("(() => { const e = document.querySelector('.doc-page .doc-src'); return document.querySelector('#docName').textContent === 'заметка.txt' && !!e && !!e.value; })()")
    ok(page.input_value('.doc-page .doc-src') == 'Первый абзац текстового файла. Он продолжается на второй строке.\n\nВторой абзац.'
       and page.locator('.doc-page .doc-img').count() == 0 and page.inner_text('#docName') == 'заметка.txt', 'a text file in UTF-8: the lines of a paragraph joined')
    page.set_input_files('#fileInput', txt1251)
    page.wait_for_function("(() => { const e = document.querySelector('.doc-page .doc-src'); return !!e && e.value.includes('Москва'); })()")
    ok(page.input_value('.doc-page .doc-src') == 'Старый текст в кодировке Windows-1251: ёлка, щука, Москва.', 'a text file in Windows-1251')
    # ================= DOCX and ODT (1.3): the launcher reads them; pages of the file, the formula in LaTeX, the footnote at the end
    page.set_input_files('#fileInput', docx)
    page.wait_for_function("document.querySelector('#docName').textContent === 'статья.docx' && document.querySelectorAll('.doc-page .doc-src').length === 2", timeout=15000)
    srcs = page.eval_on_selector_all('.doc-page .doc-src', 'es => es.map(e => e.value)')
    ok(srcs == ['Введение\n\nЭнергия частицы равна ${m}^{2}$.[1]\n\n1. Первый пункт\n\n2. Второй пункт\n\nВеличина | Значение',
                'Вторая страница статьи.\n\n[1] Сноска из Word.'], 'a DOCX: two pages as in the file, the formula in LaTeX, the list numbers, the table row, the footnote: %s' % srcs)
    note = page.inner_text('#docNote')
    ok('текст из DOCX' in page.inner_text('.doc-page .doc-meta') and 'LaTeX' in note and 'Сноски' in note and page.is_hidden('#docReadBtn'),
       'the pages say «текст из DOCX»; the note tells about formulas and footnotes; nothing to recognize: ' + note)
    calls.clear()
    page.locator('.doc-page').nth(0).locator('button', has_text=re.compile(r'^Перевести$')).click()
    ok(wait(lambda: page.inner_text('.doc-page .doc-tgt').startswith('EN[')), 'a DOCX page is translated')
    tr = [c for c in calls if isinstance(c['messages'][0]['content'], str)]
    ok(tr and '{F1}' in tr[0]['messages'][0]['content'] and '${m}^{2}$' not in tr[0]['messages'][0]['content'], 'the formula of the DOCX goes to the model as a mark')
    # ================= 1.5: «Сохранить» .docx and .odt (written by the launcher)
    ok(page.inner_text('#docSaveBtn') == 'Сохранить .txt' and page.evaluate("store.get('docSaveFormat')") == 'txt', 'the last format is remembered: .txt')
    ok(page.input_value('#docSaveWhat') == 'table', 'what to save is remembered: the table')
    page.click('#docSaveMore')
    with page.expect_download() as dl:
        page.locator('#popMenu .mi', has_text='Сохранить .docx').click()
    z = zipfile.ZipFile(dl.value.path())
    dx = z.read('word/document.xml').decode()
    cells = re.findall(r'<w:tc>.*?</w:tc>', dx)
    ok(dl.value.suggested_filename == 'статья (английский).docx' and page.inner_text('#docSaveBtn') == 'Сохранить .docx'
       and dx.count('<w:tbl>') == 2 and 'Оригинал · русский' in dx and 'Перевод · английский' in dx and '>Страница 1<' in dx and '>Страница 2<' in dx
       and '${m}^{2}$' in dx and 'EN[' in dx and 'Вторая страница статьи.' in dx and len(cells) % 2 == 0 and len(cells) >= 6,
       'saved .docx with the original: %s; a table per page, the header with the languages, %d cells' % (dl.value.suggested_filename, len(cells)))
    page.select_option('#docSaveWhat', 'tgt')
    page.click('#docSaveMore')
    with page.expect_download() as dl:
        page.locator('#popMenu .mi', has_text='Сохранить .odt').click()
    z = zipfile.ZipFile(dl.value.path())
    content = z.read('content.xml').decode()
    ok(dl.value.suggested_filename == 'статья (английский).odt' and z.namelist()[0] == 'mimetype' and z.read('mimetype') == b'application/vnd.oasis.opendocument.text'
       and 'EN[' in content and '<table:table ' not in content and '>Страница 1<' in content and 'Страница 2' not in content and '1. Первый пункт' not in content
       and page.evaluate("store.get('docSaveFormat')") == 'odt',
       'saved .odt without the original: only the translated page, no table; .odt is remembered: %s' % dl.value.suggested_filename)
    # 1.5 (the author's request of 07.12.2026): page by page — the original, then the translation; the text alone
    page.select_option('#docSaveWhat', 'pages')
    page.click('#docSaveMore')
    with page.expect_download() as dl:
        page.locator('#popMenu .mi', has_text='Сохранить .docx').click()
    dx = zipfile.ZipFile(dl.value.path()).read('word/document.xml').decode()
    order = [dx.find(x) for x in ('>Страница 1<', '>Оригинал · русский<', '>Введение<', '>Перевод · английский<', 'EN[', '>Страница 2<', 'Вторая страница статьи.')]
    ok(dl.value.suggested_filename == 'статья (английский).docx' and '<w:tbl>' not in dx and -1 not in order and order == sorted(order)
       and dx.count('>Оригинал · русский<') == 2 and dx.count('>Перевод · английский<') == 1 and dx.count('w:val="TtLabel"') == 3,
       'saved .docx page by page: page 1 — the original, then the translation, each after its label; page 2 — its original alone: %s' % order)
    page.select_option('#docSaveWhat', 'src')
    page.click('#docSaveMore')
    with page.expect_download() as dl:
        page.locator('#popMenu .mi', has_text='Сохранить .txt').click()
    data = open(dl.value.path(), 'rb').read().decode('utf-8-sig')
    ok(dl.value.suggested_filename == 'статья (оригинал).txt' and data.startswith('— Страница 1 —\r\n\r\nВведение') and 'Вторая страница статьи.' in data
       and 'EN[' not in data, 'saved the text of the pages alone (.txt): %s' % dl.value.suggested_filename)
    page.click('#docSaveMore')
    with page.expect_download() as dl:
        page.locator('#popMenu .mi', has_text='Сохранить .odt').click()
    content = zipfile.ZipFile(dl.value.path()).read('content.xml').decode()
    ok(dl.value.suggested_filename == 'статья (оригинал).odt' and 'Введение' in content and 'Вторая страница статьи.' in content and 'EN[' not in content
       and 'P_ru' in content and 'P_en' not in content, 'saved the text of the pages alone (.odt), in Russian')
    page.select_option('#docSaveWhat', 'tgt')
    rows = page.evaluate('''() => {
      const p = { src: 'A1.\\n\\nA2.', tgt: 'B1.\\n\\nB2.', tgtChunks: ['B1.\\n\\nB2.'] }; p.tgtFor = p.src;
      const joined = Object.assign({}, p, { tgt: 'B1 и B2.', tgtChunks: ['B1 и B2.'] });
      const stale = Object.assign({}, p, { src: p.src + ' Ещё.' });
      const parts = [{ text: 'x', cont: false }, { text: 'y', cont: true }, { text: 'z', cont: false }];
      return [docExportRows(p), docExportRows(joined), docExportRows(stale), docJoinParts(parts, ['X', 'Y', 'Z'], 'en'), docJoinParts(parts, ['X', 'Y', 'Z'], 'ja')];
    }''')
    ok(rows[0] == [{'src': 'A1.', 'tgt': 'B1.'}, {'src': 'A2.', 'tgt': 'B2.'}] and rows[1] == [{'src': 'A1.\n\nA2.', 'tgt': 'B1 и B2.'}]
       and rows[2] == [{'src': 'A1.\n\nA2. Ещё.', 'tgt': 'B1.\n\nB2.'}] and rows[3] == 'X Y\n\nZ' and rows[4] == 'XY\n\nZ',
       'rows of the table: paragraph by paragraph; a part with other paragraphs — one row; a changed text — the page in one row; parts of a paragraph join: %s' % rows)
    page.evaluate("store.set('docSaveFormat', 'txt'); renderDocSave()")
    # ================= 1.5: pictures inside a DOCX — pages of their own after theirs; small ones skipped, WMF counted
    page.set_input_files('#fileInput', docx_img)
    page.wait_for_function("document.querySelector('#docName').textContent === 'сканы.docx' && document.querySelectorAll('.doc-page').length === 4", timeout=15000)
    pg = page.locator('.doc-page')
    metas = [pg.nth(i).locator('.doc-meta').inner_text() for i in range(4)]
    ok(pg.nth(0).locator('.doc-src').input_value() == 'Текст перед сканом.\n\nТекст после скана.' and 'картинка из файла: scan1.png' in metas[1]
       and 'картинка из файла: scan2.png' in metas[2] and pg.nth(3).locator('.doc-src').input_value() == 'Последняя страница.'
       and pg.nth(0).locator('.doc-img').count() == 0 and pg.nth(1).locator('.doc-img img').get_attribute('src').startswith('data:image/jpeg'),
       'pictures: page 1 (text), its scan, the page of only a scan, page 3; the icon is not a page; text pages have no picture column: %s' % metas)
    note = page.inner_text('#docNote')
    ok('Картинки из файла — отдельными страницами после своих (2)' in note and 'WMF, EMF или TIFF (1)' in note, 'the note: two pictures, one WMF: ' + note)
    calls.clear()
    pg.nth(1).locator('button', has_text=re.compile(r'^Распознать$')).click()
    ok(wait(lambda: pg.nth(1).locator('.doc-src').input_value().startswith('Отсканированная'), 20), 'a picture of the document is recognized like a scan')
    ocr = [c for c in calls if isinstance(c['messages'][0]['content'], list)]
    pim = Image.open(io.BytesIO(base64.b64decode(ocr[0]['messages'][0]['content'][0]['image_url']['url'].split(',', 1)[1]))) if ocr else None
    ok(pim is not None and pim.size == (800, 600), 'the model got the picture itself: %s' % (pim.size if pim else None,))
    page.wait_for_selector('#docTransBtn:not([hidden])')
    page.screenshot(path=os.path.join(shots, '7-docx-pictures.png'), full_page=True)
    # ================= 1.5: DjVu — djvu-rs reads the file in the window; a text layer is taken as it is, scans go to the model
    calls.clear()
    page.set_input_files('#fileInput', os.path.join(FIXT, 'book.djvu'))
    page.wait_for_function("document.querySelector('#docName').textContent === 'book.djvu' && document.querySelectorAll('.doc-page').length === 3", timeout=20000)
    pg = page.locator('.doc-page')
    metas = [pg.nth(i).locator('.doc-meta').inner_text() for i in range(3)]
    ok(pg.nth(2).locator('.doc-src').input_value() == 'Third page has a text layer.\n\nВторой абзац этой страницы.' and 'текст из DjVu' in metas[2]
       and 'картинка' in metas[0] and 'картинка' in metas[1] and pg.nth(0).locator('.doc-src').input_value() == ''
       and pg.nth(2).locator('.doc-page-head button', has_text='Распознать моделью').is_visible(),
       'book.djvu: pages 1 and 2 are scans, page 3 — its text layer, two paragraphs by its separators: %s' % metas)
    ok(wait(lambda: page.evaluate("(() => { const im = [...document.querySelectorAll('.doc-page .doc-img img')]; return im.length === 3 && im.every(i => (i.getAttribute('src') || '').startsWith('data:image/jpeg')); })()"), 20),
       'small pictures of the three pages (djvu-rs draws them)')
    ok(not calls, 'opening a DjVu asks the model nothing')
    pg.nth(1).locator('button', has_text=re.compile(r'^Распознать$')).click()
    ok(wait(lambda: pg.nth(1).locator('.doc-src').input_value().startswith('Отсканированная'), 20), 'a DjVu scan page is recognized by the model')
    ocr = [c for c in calls if isinstance(c['messages'][0]['content'], list)]
    pim = Image.open(io.BytesIO(base64.b64decode(ocr[0]['messages'][0]['content'][0]['image_url']['url'].split(',', 1)[1]))).convert('RGB') if ocr else None
    band = pim.getpixel((pim.size[0] // 2, pim.size[1] - 30)) if pim else (0, 0, 0)
    ok(pim is not None and 1500 < pim.size[1] <= 1600 and pim.size[0] < pim.size[1] and band[2] > band[0] + 30,
       'the page went to the model drawn at about 1600 pixels, in colour: %s %s' % (pim.size if pim else None, band))
    page.wait_for_selector('#docTransBtn:not([hidden])')
    # 1.5: nothing translated yet — «Сохранить» only for the text of the pages
    ok(page.is_disabled('#docSaveBtn'), 'no translation: «Сохранить» (the translation only) is off')
    page.select_option('#docSaveWhat', 'src')
    ok(page.is_enabled('#docSaveBtn'), '«только текст страниц»: «Сохранить» is on — the pages have text')
    page.select_option('#docSaveWhat', 'tgt')
    # 1.5: with the checkbox a page with a text layer waits for the model too — unless it was corrected by hand; its own
    # button gives it to the model anyway
    page.check('#docOcrLayer')
    ok(page.evaluate('DOC.pages.filter(docUnread).map(p => p.n)') == [1, 3], 'with the checkbox: the scan page 1 and page 3 (a text layer) wait for the model')
    page.uncheck('#docOcrLayer')
    pg.nth(2).locator('.doc-src').fill('Third page has a text layer, corrected.')
    page.check('#docOcrLayer')
    ok(page.evaluate('DOC.pages.filter(docUnread).map(p => p.n)') == [1], 'page 3 corrected by hand does not: only the scan page 1')
    calls.clear()
    pg.nth(2).locator('.doc-page-head button', has_text='Распознать моделью').click()
    ok(wait(lambda: pg.nth(2).locator('.doc-src').input_value().startswith('Отсканированная') and page.evaluate('docCtl === null'), 20),
       '«Распознать моделью» of a DjVu page with a text layer: the model\'s text replaced it')
    ocr = [c for c in calls if isinstance(c['messages'][0]['content'], list)]
    ok(len(ocr) == 1 and pg.nth(2).locator('.doc-page-head button', has_text='Распознать заново').is_visible(), 'one picture request; now «Распознать заново»')
    # 1.5 (the author's request of 07.12.2026): the buttons of a page — for this page only
    page.uncheck('#docOcrLayer')
    a1 = pg.nth(0).locator('.doc-page-head button', has_text='Распознать и перевести')
    ok(a1.is_visible() and pg.nth(2).locator('.doc-page-head button', has_text='Распознать и перевести').is_hidden()
       and pg.nth(0).locator('.doc-save-btn').inner_text() == 'Сохранить .txt' and pg.nth(0).locator('.doc-save-btn').is_disabled()
       and pg.nth(0).locator('.doc-save-what').input_value() == 'tgt',
       'page 1 (a scan, no text): «Распознать и перевести», «Сохранить .txt» (off: no translation), «только перевод»; page 3 (text): no «Распознать и перевести»')
    calls.clear()
    a1.click()
    ok(wait(lambda: pg.nth(0).locator('.doc-tgt').inner_text().startswith('EN[') and page.evaluate('docCtl === null'), 30),
       '«Распознать и перевести» of page 1: recognized and translated')
    ok(pg.nth(1).locator('.doc-tgt').inner_text() == '' and pg.nth(2).locator('.doc-tgt').inner_text() == ''
       and pg.nth(0).locator('.doc-src').input_value().startswith('Отсканированная') and a1.is_hidden()
       and pg.nth(0).locator('.doc-save-btn').is_enabled() and pg.nth(1).locator('.doc-save-btn').is_disabled(),
       'only page 1: the others not translated; its «Сохранить» is on, that of page 2 is off')
    with page.expect_download() as dl:
        pg.nth(0).locator('.doc-save-btn').click()
    data = open(dl.value.path(), 'rb').read().decode('utf-8-sig')
    ok(dl.value.suggested_filename == 'book, страница 1 (английский).txt' and data.startswith('— Страница 1 —\r\n\r\nEN[')
       and 'Страница 2' not in data and 'Страница 3' not in data, 'the «Сохранить» of page 1 saves page 1 alone: %s' % dl.value.suggested_filename)
    pg.nth(1).locator('.doc-save-what').select_option('src')
    ok(page.input_value('#docSaveWhat') == 'src' and pg.nth(2).locator('.doc-save-what').input_value() == 'src'
       and pg.nth(1).locator('.doc-save-btn').is_enabled() and page.evaluate("store.get('docSaveWhat')") == 'src',
       'the list of a page is the same for all: the top and the other pages follow; page 2 (text, no translation) can be saved')
    pg.nth(1).locator('.doc-save-more').click()
    with page.expect_download() as dl:
        page.locator('#popMenu .mi', has_text='Сохранить .odt').click()
    content = zipfile.ZipFile(dl.value.path()).read('content.xml').decode()
    ok(dl.value.suggested_filename == 'book, страница 2 (оригинал).odt' and 'Отсканированная' in content and 'Страница 1' not in content
       and page.inner_text('#docSaveBtn') == 'Сохранить .odt' and pg.nth(0).locator('.doc-save-btn').inner_text() == 'Сохранить .odt',
       'the ▾ of page 2: its text alone in .odt; the format is shared too: %s' % dl.value.suggested_filename)
    page.select_option('#docSaveWhat', 'tgt')
    page.evaluate("store.set('docSaveFormat', 'txt'); renderDocSave()")
    ok(pg.nth(1).locator('.doc-save-what').input_value() == 'tgt' and pg.nth(1).locator('.doc-save-btn').inner_text() == 'Сохранить .txt',
       'back: the pages follow the top')
    page.screenshot(path=os.path.join(shots, '8-djvu.png'), full_page=True)
    page.set_input_files('#fileInput', os.path.join(FIXT, 'lines.djvu'))
    page.wait_for_function("document.querySelector('#docName').textContent === 'lines.djvu' && document.querySelectorAll('.doc-page').length === 1", timeout=20000)
    t1 = page.input_value('.doc-page .doc-src')
    ok(t1 == ('Глава первая\n\nПервый абзац книги начинается с отступа. Строки этого абзаца идут одна за другой без пустых промежутков, '
              'как в обычной книге.\n\nВторой абзац тоже с отступа: прежняя строка закончилась раньше края. Слово с переносом соединяется.'
              '\n\nПосле промежутка — третий абзац.'), 'a text layer of lines only: paragraphs by the indents, the heading and the gap; the hyphen joined: %r' % t1)
    page.set_input_files('#fileInput', os.path.join(FIXT, 'article.djvu'))
    page.wait_for_function("document.querySelector('#docName').textContent === 'article.djvu' && document.querySelectorAll('.doc-page').length === 2", timeout=20000)
    a1, a2 = [page.locator('.doc-page .doc-src').nth(i).input_value() for i in range(2)]
    ok(a1.startswith('Введение\n\nЭто первый абзац статьи.') and a1.count('\n\n') == 2 and 'pdf2djvu.\n\nВторой абзац' in a1
       and a2.startswith('The second page is in English.') and '\n' not in a2, 'a DjVu made from a PDF (words only): %r / %r' % (a1, a2))
    page.set_input_files('#fileInput', os.path.join(FIXT, 'indirect.djvu'))
    page.wait_for_function("document.querySelector('#docNote').textContent.includes('DjVu')", timeout=15000)
    ok('разделена на несколько файлов' in page.inner_text('#docNote') and not page.locator('.doc-page').count(), 'a DjVu split into several files: ' + page.inner_text('#docNote'))
    bad = os.path.join(fx, 'broken.djvu')
    with open(bad, 'wb') as f: f.write(open(os.path.join(FIXT, 'book.djvu'), 'rb').read()[:300])
    page.set_input_files('#fileInput', bad)
    page.wait_for_function("document.querySelector('#docName').textContent === 'broken.djvu' && document.querySelector('#docNote').textContent.includes('DjVu')", timeout=15000)
    ok('повреждён' in page.inner_text('#docNote') and not page.locator('.doc-page').count(), 'a damaged DjVu: ' + page.inner_text('#docNote'))
    # 1.5 (the author's report of 08.12.2026): a book of more than 500 pages with text on every page opens without
    # freezing the window. A DjVu of 607 pages froze it at «481 из 500»: every page sized its text field by itself, each
    # time a layout of the whole document. Now only the pages near the view are sized (and get their small pictures,
    # all in one layout), the others when they come into view.
    # 1.6 (the author's decision of 09.12.2026): «страницы с … по …», all by default; a PDF or DjVu of more than 50
    # pages asks before reading its pages which ones to open (all — Enter), and the document window has the fields too.
    page.evaluate("""() => { window.__longest = 0; new PerformanceObserver((l) => { for (const e of l.getEntries())
      window.__longest = Math.max(window.__longest, e.duration); }).observe({ entryTypes: ['longtask'] }); }""")
    t0 = time.time()
    page.set_input_files('#fileInput', book_pdf)
    page.wait_for_selector('.doc-ask', timeout=60000)
    ask = page.inner_text('.doc-ask')
    ok('В файле 520 страниц. Какие открыть?' in ask and page.is_checked('.doc-ask input[type=radio] >> nth=0')
       and page.input_value('.doc-ask .doc-num >> nth=0') == '1' and page.input_value('.doc-ask .doc-num >> nth=1') == '520'
       and page.is_hidden('.doc-bar') and not page.locator('.doc-page').count(),
       'a book of 520 pages: before its pages are read — which ones to open (all by default, 1–520): %s' % ask.replace('\n', ' | '))
    page.screenshot(path=os.path.join(shots, '9-pages-ask.png'))
    page.evaluate("() => { window.__longest = 0; }")
    page.keyboard.press('Enter')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 520"
                           " && /px$/.test(document.querySelector('.doc-page .doc-src').style.height)", timeout=120000)
    opened = time.time() - t0
    page.wait_for_timeout(1500)
    st = page.evaluate("""() => { const ts = Array.from(document.querySelectorAll('.doc-page .doc-src'));
      return { sized: ts.filter(t => /px$/.test(t.style.height)).length, h0: ts[0].offsetHeight, text: ts[0].value.length,
               longest: Math.round(window.__longest), note: document.querySelector('#docNote').textContent }; }""")
    rng = lambda: page.evaluate("() => { const f = document.querySelectorAll('#docRange .doc-num'); return [f[0].value, f[1].value, document.querySelector('#docRange').innerText.replace(/\\s+/g, ' ').trim()]; }")
    ok(st['sized'] < 40 and st['h0'] > 250 and st['text'] > 1500 and not st['note'] and page.is_visible('.doc-bar'),
       'Enter — all 520 pages open; only the pages near the view are sized (%d of them), the first one to its text (%d px)' % (st['sized'], st['h0']))
    ok(st['longest'] < 2500, 'the window does not freeze: the longest task %d ms (opened in %.1f s)' % (st['longest'], opened))
    r = rng()
    ok(r[:2] == ['1', '520'] and 'Страницы с по из 520 Показать' == r[2], 'the row «Страницы с 1 по 520 из 520» (no «Все страницы»: all are shown): %s' % r)
    page.evaluate("() => { const s = document.querySelectorAll('.doc-page'); s[s.length - 1].scrollIntoView(); }")
    ok(wait(lambda: page.evaluate("""() => { const s = document.querySelectorAll('.doc-page'), p = s[s.length - 1];
      return /px$/.test(p.querySelector('.doc-src').style.height) && !!p.querySelector('.doc-img img').getAttribute('src'); }"""), 20),
       'the last page is sized and drawn when it comes into view')
    # pages 100–150: only they are shown; the work on a page stays when other pages are shown
    page.fill('#docRange .doc-num >> nth=0', '100'); page.fill('#docRange .doc-num >> nth=1', '150')
    page.click('#docRange button:text-is("Показать")')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 51")
    heads = page.locator('.doc-page-head b')
    ok(heads.nth(0).inner_text() == 'Страница 100' and heads.nth(50).inner_text() == 'Страница 150' and page.is_visible('#docRange button:text-is("Все страницы")'),
       'pages 100–150: 51 pages with their numbers in the file; «Все страницы» appears')
    page.locator('.doc-page .doc-src').nth(20).fill('Page 120, corrected by hand.')
    ok(page.evaluate("docSaveName('docx', 'src')") == 'long, страницы 100–150 (оригинал).docx' and page.evaluate("docSaveName('docx', 'src', [DOC.pages[0]])") == 'long, страница 100 (оригинал).docx',
       'the file name says which pages: %s' % page.evaluate("docSaveName('docx', 'src')"))
    page.click('#docRange button:text-is("Все страницы")')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 520")
    ok(page.locator('.doc-page .doc-src').nth(119).input_value() == 'Page 120, corrected by hand.' and rng()[:2] == ['1', '520'],
       '«Все страницы»: 520 again, page 120 keeps its corrected text')
    # the numbers are put in order and into the book: 150…100 → 100–150; 0…9999 → all
    page.fill('#docRange .doc-num >> nth=0', '150'); page.fill('#docRange .doc-num >> nth=1', '100')
    page.press('#docRange .doc-num >> nth=1', 'Enter')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 51")
    ok(rng()[:2] == ['100', '150'] and page.locator('.doc-page .doc-src').nth(20).input_value() == 'Page 120, corrected by hand.', '«с 150 по 100» (Enter) — pages 100–150')
    page.fill('#docRange .doc-num >> nth=0', '0'); page.fill('#docRange .doc-num >> nth=1', '9999')
    page.click('#docRange button:text-is("Показать")')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 520")
    ok(rng()[:2] == ['1', '520'], '«с 0 по 9999» — all pages, 1–520')
    # the question again: pages 500–520 only; then all — the missing pages are read from the file then
    page.set_input_files('#fileInput', book_pdf)
    page.wait_for_selector('.doc-ask')
    page.fill('.doc-ask .doc-num >> nth=0', '500')
    ok(page.is_checked('.doc-ask input[type=radio] >> nth=1'), 'typing a number chooses «Страницы с … по …»')
    page.click('.doc-ask button:text-is("Открыть")')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 21")
    ok(page.locator('.doc-page-head b').nth(0).inner_text() == 'Страница 500' and page.evaluate('DOC.all.length') == 21 and rng()[:2] == ['500', '520'],
       'pages 500–520: only they are read from the file (21)')
    page.click('#docRange button:text-is("Все страницы")')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 520", timeout=60000)
    ok(page.evaluate('DOC.all.length') == 520 and 'Line 1 of page 7:' in page.locator('.doc-page .doc-src').nth(6).input_value(), '«Все страницы» reads pages 1–499 from the file')
    # «Отмена»: the file is not opened
    page.set_input_files('#fileInput', book_pdf)
    page.wait_for_selector('.doc-ask')
    page.click('.doc-ask button:text-is("Отмена")')
    page.wait_for_function("document.querySelector('#docView').hidden")
    ok(page.evaluate('DOC === null') and page.inner_text('#fileLabel') == 'Файл' and page.is_hidden('#docRange'), '«Отмена» — no document, back to the work window')
    # no more than DOCS.maxPages at a time (1000; here 300): the others — with the fields
    page.evaluate('DOCS.maxPages = 300')
    page.set_input_files('#fileInput', book_pdf)
    page.wait_for_selector('.doc-ask')
    ok('Все страницы (за раз — первые 300)' in page.inner_text('.doc-ask'), 'more pages than open at a time: the question says so')
    page.keyboard.press('Enter')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 300", timeout=60000)
    ok('За раз открывается не больше 300 страниц: открыты страницы 1–300 из 520.' in page.inner_text('#docNote') and rng()[:2] == ['1', '300'],
       'the first 300 open, the note says which: ' + page.inner_text('#docNote'))
    page.fill('#docRange .doc-num >> nth=0', '301'); page.fill('#docRange .doc-num >> nth=1', '520')
    page.click('#docRange button:text-is("Показать")')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 220", timeout=60000)
    ok(page.locator('.doc-page-head b').nth(0).inner_text() == 'Страница 301' and not page.inner_text('#docNote'), 'pages 301–520 with the fields')
    page.evaluate('DOCS.maxPages = 1000')
    # a DjVu (here: more than 2 pages ask) — the third page alone, then all
    page.evaluate('DOCS.askPagesOver = 2')
    page.set_input_files('#fileInput', os.path.join(FIXT, 'book.djvu'))
    page.wait_for_selector('.doc-ask')
    page.fill('.doc-ask .doc-num >> nth=0', '3')
    page.press('.doc-ask .doc-num >> nth=0', 'Enter')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 1")
    ok(page.inner_text('.doc-page-head b') == 'Страница 3' and 'текст из DjVu' in page.inner_text('.doc-page .doc-meta') and rng()[:2] == ['3', '3'],
       'a DjVu: page 3 alone (its text layer), the title keeps its number')
    page.click('#docRange button:text-is("Все страницы")')
    page.wait_for_function("document.querySelectorAll('.doc-page').length === 3")
    ok(page.locator('.doc-page-head b').nth(0).inner_text() == 'Страница 1' and page.locator('.doc-page .doc-meta').nth(0).inner_text().startswith('картинка'), 'a DjVu: all 3 pages (1 and 2 are scans)')
    page.evaluate('DOCS.askPagesOver = 50')
    page.set_input_files('#fileInput', odt)
    page.wait_for_function("document.querySelector('#docName').textContent === 'заметки.odt' && document.querySelectorAll('.doc-page .doc-src').length === 1", timeout=15000)
    ok(page.input_value('.doc-page .doc-src') == 'Заметки\n\nАбзац из LibreOffice.' and 'текст из ODT' in page.inner_text('.doc-page .doc-meta'), 'an ODT opens: ' + page.input_value('.doc-page .doc-src'))
    page.set_input_files('#fileInput', olddoc)
    page.wait_for_function("document.querySelector('#docNote').textContent.includes('.doc')", timeout=15000)
    ok('.docx' in page.inner_text('#docNote') and not page.locator('.doc-page').count(), 'the old .doc: what to do with it: ' + page.inner_text('#docNote'))
    page.set_input_files('#fileInput', txt1251)
    page.wait_for_function("(() => { const e = document.querySelector('.doc-page .doc-src'); return !!e && e.value.includes('Москва'); })()")
    page.click('#closeDocBtn')
    ok(page.is_hidden('#docView') and page.inner_text('#fileLabel') == 'Документ', 'back to the main window; «Файл» became «Документ»')
    page.click('#fileBtn')
    ok(page.is_visible('#docView') and page.inner_text('#docName') == 'old-1251.txt', '«Документ» returns to it')
    page.click('#closeDocBtn')
    b64 = base64.b64encode(open(png, 'rb').read()).decode()
    page.evaluate("""(b) => { const bytes = Uint8Array.from(atob(b), c => c.charCodeAt(0));
      const dt = new DataTransfer(); dt.items.add(new File([bytes], 'clip.png', { type: 'image/png' }));
      document.querySelector('#src').dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true })); }""", b64)
    page.wait_for_function("document.querySelector('#docName').textContent === 'Снимок экрана.png' && document.querySelectorAll('.doc-page').length === 1", timeout=15000)
    ok(page.is_visible('#docView') and page.locator('.doc-page .doc-img').count() == 1, 'a pasted picture opens as a document')
    page.evaluate("""() => { const dt = new DataTransfer(); dt.items.add(new File(['Перетащенный текст.'], 'drop.txt', { type: 'text/plain' }));
      document.body.dispatchEvent(new DragEvent('drop', { dataTransfer: dt, bubbles: true, cancelable: true })); }""")
    page.wait_for_function("document.querySelector('#docName').textContent === 'drop.txt'")
    ok(page.input_value('.doc-page .doc-src') == 'Перетащенный текст.', 'a dropped file opens')
    acc = page.get_attribute('#fileInput', 'accept')
    ok('.pdf' in acc and 'image/*' in acc and '.docx' in acc and '.odt' in acc and '.djvu' in acc, 'the file picker offers pictures, PDF, DjVu, DOCX, ODT, text')

    # ================= the model menu; deleting the picture file
    page.click('#closeDocBtn')
    page.click('#modelBtn'); page.wait_for_selector('#modelMenu:not([hidden])')
    menu = page.inner_text('#modelMenu')
    ok('Картинки и речь для Gemma 4 (файлы mmproj)' in menu and '✓ Test · картинки и речь' in menu and 'работает: модель читает картинки' in menu,
       'the model menu: the picture file, in use')
    page.screenshot(path=os.path.join(shots, '5-menu.png'))
    page.keyboard.press('Escape')
    code, _ = api('DELETE', '/api/vision/mm-test')
    ok(code == 200 and wait(lambda: state()['phase'] == 'ready' and not state()['vision']['loaded'], 40), 'deleted: the engine works again without it')
    ok(not os.path.exists(os.path.join(ROOT, 'models', 'mmproj-test.gguf')), 'the file is gone')
    page.set_input_files('#fileInput', png)
    page.wait_for_selector('#docView:not([hidden]) .doc-page')
    # the page asks for the state itself (every 0,7 s while the engine starts): «Распознать» needs it «ready», not only
    # without the picture file — the state seen while the engine restarted is «starting» (08.12.2026: a race)
    page.wait_for_function("STATE && STATE.phase === 'ready' && STATE.vision && !STATE.vision.loaded", timeout=15000)
    calls.clear()
    page.click('#docReadBtn')
    page.wait_for_selector('#docView .dl-confirm')
    page.locator('#docView .dl-confirm button', has_text='Отмена').click()
    page.wait_for_selector('#docReadBtn:not([hidden])')
    ok(not calls and not page.locator('#docView .dl-confirm').count(), '«Распознать» asks again; «Отмена» — nothing is sent')

    # ================= a picture file the engine cannot load: the model goes on without pictures
    code, _ = api('POST', '/api/model', {'id': 'q8'})
    ok(code == 200 and wait(lambda: state()['phase'] == 'ready' and state()['active_model'] == 'q8', 90), 'the second test model is ready')
    page.wait_for_function("STATE && STATE.phase === 'ready' && STATE.vision && STATE.vision.current === 'mm-broken'", timeout=30000)
    page.set_input_files('#fileInput', png)
    page.wait_for_function("document.querySelector('#docName').textContent === 'scan.png' && document.querySelectorAll('.doc-page').length === 1", timeout=15000)
    calls.clear()
    page.click('#docReadBtn')
    page.wait_for_selector('#docView .dl-confirm')
    page.locator('#docView .dl-confirm button.primary').click()
    page.wait_for_function("document.querySelector('#docNote').textContent.includes('Сообщение движка')", timeout=60000)
    note = page.inner_text('#docNote')
    ok('не смогла работать с файлом для картинок' in note and 'GGUF' in note, 'the window says why: ' + note[:220])
    st = state()
    log = open(os.path.join(ROOT, 'data', 'logs', 'launcher.log'), encoding='utf-8', errors='replace').read()
    ok(not st['vision']['on'] and 'GGUF' in st['vision']['error'] and 'it starts again without it' in log and '--mmproj' in log,
       'the real engine was given the broken file, failed, and starts without it: %s' % st['vision']['error'][:120])
    ok(wait(lambda: state()['phase'] == 'ready' and not state()['engine_info']['vision'], 40), 'the engine works again, without pictures')
    ok(not calls and page.input_value('.doc-page .doc-src') == '' and page.is_visible('#docReadBtn'), 'nothing went to the model; the page is still to be read')
    page.click('#closeDocBtn')
    page.fill('#src', 'Проверка после сбоя.')
    page.click('#goBtn')
    ok(wait(lambda: any(isinstance(c['messages'][0]['content'], str) for c in calls), 30), 'translation works after it')
    ok(not errs, 'no page errors: %s' % errs[:3])
    b.close()

print('FAILS: %d of %d' % (sum(r.startswith('FAIL') for r in res), len(res)))
