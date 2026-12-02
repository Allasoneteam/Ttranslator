#!/usr/bin/env python3
"""Writes the DjVu files of this folder (1.5) for e2e_files.py — they are kept in the repository, so the tests need
nothing of this. To make them again: DjVuLibre (djvulibre-bin: cjb2, c44, djvused, djvm, djvmcvt), pdf2djvu,
LibreOffice (soffice) and Pillow; then `python3 source/tests/fixtures/make_djvu.py`.

  book.djvu      three pages: a bitonal scan without text, a colour photo page (IW44) without text, a page with a text
                 layer of paragraphs (the separators the recognizing program leaves; 40 letters or more, as a page with
                 text must have — DOCS.pdfTextMin)
  lines.djvu     a book page whose text layer has lines only: paragraphs — by first-line indents and a gap
  article.djvu   made from a PDF by pdf2djvu: words only, shared annotations, two pages of text
  indirect.djvu  the index file of a DjVu split into several files (it cannot be opened alone)
"""
import os
import shutil
import subprocess
import sys
import tempfile

from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
FONT = '/usr/share/fonts/truetype/dejavu/DejaVuSerif.ttf'
BOLD = '/usr/share/fonts/truetype/dejavu/DejaVuSerif-Bold.ttf'


def run(*cmd, cwd=None):
    subprocess.run(cmd, check=True, cwd=cwd, stdout=subprocess.DEVNULL)


def text_page(lines, size=(1700, 2200), font=40):
    f = ImageFont.truetype(FONT, font)
    im = Image.new('L', size, 255)
    d = ImageDraw.Draw(im)
    for i, s in enumerate(lines):
        d.text((150, 150 + 70 * i), s, font=f, fill=0)
    return im


def book(tmp):
    text_page(['Scanned page one.', 'The model reads this text.']).convert('1').save(f'{tmp}/p1.pbm')
    im = text_page(['Second page, a photo.', 'A coloured background.'], (850, 1100), 30).convert('RGB')
    ImageDraw.Draw(im).rectangle((0, 900, 850, 1100), fill=(200, 220, 255))
    im.save(f'{tmp}/p2.ppm')
    text_page(['Third page has a text layer.', 'Второй абзац этой страницы.']).convert('1').save(f'{tmp}/p3.pbm')
    run('cjb2', '-dpi', '200', 'p1.pbm', 'p1.djvu', cwd=tmp)
    run('c44', '-dpi', '100', 'p2.ppm', 'p2.djvu', cwd=tmp)
    run('cjb2', '-dpi', '200', 'p3.pbm', 'p3.djvu', cwd=tmp)
    with open(f'{tmp}/p3.txt', 'w', encoding='utf-8') as t:   # DjVu: y from the bottom
        t.write('(page 0 0 1700 2200\n'
                ' (para 150 1960 1100 2050\n'
                '  (line 150 2000 1100 2050 (word 150 2000 420 2050 "Third") (word 440 2000 600 2050 "page")'
                ' (word 620 2000 720 2050 "has") (word 740 2000 770 2050 "a"))\n'
                '  (line 150 1960 900 1995 (word 150 1960 400 1995 "text") (word 420 1960 650 1995 "layer.")))\n'
                ' (para 150 1880 1250 1930\n'
                '  (line 150 1880 1250 1930 (word 150 1880 450 1930 "Второй") (word 470 1880 700 1930 "абзац")'
                ' (word 720 1880 900 1930 "этой") (word 920 1880 1250 1930 "страницы."))))\n')
    run('djvused', 'p3.djvu', '-e', 'select 1; set-txt p3.txt', '-s', cwd=tmp)
    run('djvm', '-c', f'{HERE}/book.djvu', 'p1.djvu', 'p2.djvu', 'p3.djvu', cwd=tmp)
    os.makedirs(tmp + '/ind')
    run('djvmcvt', '-i', f'{HERE}/book.djvu', tmp + '/ind', 'index.djvu')
    shutil.copy(f'{tmp}/ind/index.djvu', f'{HERE}/indirect.djvu')


def lines(tmp):
    W, H, M = 1275, 1650, 120
    f, fb = ImageFont.truetype(FONT, 30), ImageFont.truetype(BOLD, 36)
    im = Image.new('L', (W, H), 255)
    d = ImageDraw.Draw(im)
    rows, y = [], 140
    def put(x, s, font, step=44):
        nonlocal y
        rows.append((x, y, s, font))
        y += step
    put(430, 'Глава первая', fb, 90)
    for i, s in enumerate(['Первый абзац книги начинается с отступа. Строки', 'этого абзаца идут одна за другой без пустых',
                           'промежутков, как в обычной книге.']):
        put(M + (60 if i == 0 else 0), s, f)
    for i, s in enumerate(['Второй абзац тоже с отступа: прежняя строка', 'закончилась раньше края. Слово с перено-',
                           'сом соединяется.']):
        put(M + (60 if i == 0 else 0), s, f)
    y += 50
    put(M + 60, 'После промежутка — третий абзац.', f)
    sexp = [f'(page 0 0 {W} {H}']
    for x, top, s, font in rows:
        d.text((x, top), s, font=font, fill=0)
        x0, y0, x1, y1 = d.textbbox((x, top), s, font=font)
        sexp.append(f' (line {x0} {H - y1} {x1} {H - y0} "{s}")')
    sexp[-1] += ')'
    im.convert('1').save(f'{tmp}/lines.pbm')
    with open(f'{tmp}/lines.txt', 'w', encoding='utf-8') as t:
        t.write('\n'.join(sexp) + '\n')
    run('cjb2', '-dpi', '150', 'lines.pbm', f'{HERE}/lines.djvu', cwd=tmp)
    run('djvused', f'{HERE}/lines.djvu', '-e', 'select 1; set-txt lines.txt', '-s', cwd=tmp)


def article(tmp):
    with open(f'{tmp}/article.html', 'w', encoding='utf-8') as h:
        h.write('<html><body style="font-family: DejaVu Serif; font-size: 13pt"><h2>Введение</h2>'
                '<p>Это первый абзац статьи. Он достаточно длинный, чтобы занять несколько строк на странице и проверить, '
                'как соединяются строки одного абзаца в тексте из файла DjVu, сделанного из PDF программой pdf2djvu.</p>'
                '<p>Второй абзац: энергия частицы равна E = mc². Он короче первого.</p>'
                '<p style="page-break-before: always">The second page is in English. It has one paragraph of text that '
                'is long enough to wrap onto a second line of the page.</p></body></html>')
    run('soffice', '--headless', '--convert-to', 'pdf', 'article.html', cwd=tmp)
    run('pdf2djvu', '-q', '-o', f'{HERE}/article.djvu', 'article.pdf', cwd=tmp)


if __name__ == '__main__':
    with tempfile.TemporaryDirectory() as tmp:
        book(tmp)
        lines(tmp)
        article(tmp)
    for n in ('book', 'lines', 'article', 'indirect'):
        print(n, os.path.getsize(f'{HERE}/{n}.djvu'))
    sys.exit(0)
