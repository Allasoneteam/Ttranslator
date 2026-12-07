# 1.5 (the author's decisions of 02.12.2026): a text longer than 1000 characters and the history of translations.
#   - a long text, no setting: «Перевести» says the text is longer than 1000 characters and offers «Перевести как
#     документ» — the text opens in the document view («Текст из поля», pages of up to 3000 characters) and is
#     translated by parts at once, with the context of the field; the model is asked nothing before the click;
#   - «Настройки» → «Не ограничивать длину текста» (config.json): the counter says the text will be translated as a
#     document, «Перевести» opens the document view at once; editing (the same language) stays limited to 1000;
#   - the history is off by default: no «История» button, nothing in data/history; the welcome window and «Настройки»
#     turn it on (config.json); a translation of the main window and a translated document become entries; the list:
#     newest first, search, «Все варианты», «Перевести снова» (the text, the languages and the context come back, a new
#     translation), «Открыть» (the document with its translation, no model), the bin deletes one, «Стереть всё» asks
#     once more and erases the files; turned off and empty — the button goes.
# Usage: e2e_v15.py <work> <ui_url> <root>
import sys, json, os, re, time, glob, urllib.request
from playwright.sync_api import sync_playwright
W, URL, ROOT = sys.argv[1], sys.argv[2].rstrip('/'), sys.argv[3]
shots = os.path.join(W, 'shots', 'v15'); os.makedirs(shots, exist_ok=True)
res = []
def ok(c, m): res.append(('OK  ' if c else 'FAIL') + ' ' + m); print(res[-1], flush=True)
def state(): return json.load(urllib.request.urlopen(URL + '/api/state', timeout=10))
def history_files(): return sorted(glob.glob(os.path.join(ROOT, 'data', 'history', '*.json')))

calls = []
def sse(text):
    words = text.split(' ')
    body = ''.join('data: ' + json.dumps({'choices': [{'delta': {'content': (w if i == 0 else ' ' + w)}}]}) + '\n\n' for i, w in enumerate(words))
    return body + 'data: ' + json.dumps({'choices': [{'delta': {}, 'finish_reason': 'stop'}], 'timings': {'predicted_per_second': 20}}) + '\n\ndata: [DONE]\n\n'
def reply(route):
    body = json.loads(route.request.post_data)
    calls.append(body)
    content = body['messages'][-1]['content'] if isinstance(body['messages'][-1]['content'], str) else ''
    src = content.split('\n\n')[-1]
    route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse('EN[' + str(len(src)) + '] ' + src[:30]))

SENT = 'Это предложение длинного текста, оно нужно для проверки перевода по частям.'
LONG = '\n\n'.join(' '.join([SENT] * 5) for _ in range(11))   # 11 paragraphs, about 4200 characters
SHORT = 'Короткий текст для истории переводов.'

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
    s0 = state()
    ok(s0['settings'].get('no_text_limit') is False and s0['settings'].get('history') is False and s0.get('history_count') == 0,
       'by default: the text is limited, no history: %s, %s' % ({k: s0['settings'].get(k) for k in ('no_text_limit', 'history')}, s0.get('history_count')))
    ok(page.is_hidden('#historyBtn') and not history_files(), 'no «История» button, no data/history')

    # ================= a long text without the setting: the message offers «Перевести как документ»
    page.select_option('#srcSel', 'ru'); page.select_option('#tgtSel', 'en')
    page.fill('#ctx', 'научная статья')
    page.fill('#src', LONG); page.wait_for_timeout(300)
    n = len(page.input_value('#src'))
    c = page.inner_text('#counter')
    ok(n > 4000 and c == '%d из 1000' % n and page.evaluate("document.querySelector('#counter').style.color") == 'var(--danger)', 'the counter, red: ' + c)
    calls.clear()
    page.click('#goBtn')
    page.wait_for_timeout(400)
    fe = page.inner_text('#formError')
    ok(fe.startswith('Текст длиннее 1000 знаков (сейчас %d) — его можно перевести как документ, по частям:' % n)
       and page.locator('#formError button').inner_text() == 'Перевести как документ' and not calls,
       'the message with the button; the model is asked nothing: ' + fe)
    page.screenshot(path=os.path.join(shots, '1-long-text.png'))
    page.click('#formError button')
    page.wait_for_selector('#docView:not([hidden]) .doc-page')
    ok(page.inner_text('#docName') == 'Текст из поля' and page.locator('.doc-page').count() == 2 and page.inner_text('#formError') == '',
       'the document view: «Текст из поля», %d pages' % page.locator('.doc-page').count())
    ok(wait(lambda: all(page.locator('.doc-page .doc-tgt').nth(i).inner_text().startswith('EN[') for i in range(2)), 40), 'both pages translated by parts')
    page.wait_for_selector('#docTransBtn:not([hidden])')
    tr = [x for x in calls if isinstance(x['messages'][-1]['content'], str)]
    ok(len(tr) >= 5 and all('into English' in x['messages'][-1]['content'] and 'научная статья' in x['messages'][-1]['content'] for x in tr),
       'the translation prompt of the main window, with the context of the field: %d requests' % len(tr))
    ok(page.input_value('#src') == LONG, 'the text stays in the field')
    page.click('#closeDocBtn')

    # ================= «Не ограничивать длину текста»: at once as a document
    page.click('#settingsBtn')
    page.wait_for_selector('#settingsView:not([hidden])')
    ok(page.is_visible('#setNoLimit') and not page.is_checked('#setNoLimit') and page.is_visible('#setHistory') and not page.is_checked('#setHistory'),
       'Settings: «Не ограничивать длину текста» and «Вести историю переводов», both off')
    page.check('#setNoLimit')
    ok(wait(lambda: state()['settings']['no_text_limit'] is True, 10), 'no_text_limit in config.json')
    page.click('#closeSettingsBtn')
    c = page.inner_text('#counter')
    ok(c == '%d · переведётся как документ' % n and page.evaluate("document.querySelector('#counter').style.color") == '', 'the counter: ' + c)
    calls.clear()
    page.click('#goBtn')
    page.wait_for_selector('#docView:not([hidden]) .doc-page')
    ok(page.inner_text('#formError') == '' and wait(lambda: page.locator('.doc-page .doc-tgt').nth(1).inner_text().startswith('EN['), 40),
       '«Перевести» opens the document view at once and translates')
    page.wait_for_selector('#docTransBtn:not([hidden])')
    page.click('#closeDocBtn')
    # editing (the same language) is limited to 1000 characters as before
    page.select_option('#tgtSel', 'ru')
    calls.clear()
    page.click('#goBtn'); page.wait_for_timeout(400)
    fe = page.inner_text('#formError')
    ok('Сократите его или переведите по частям' in fe and not page.locator('#formError button').count() and page.is_hidden('#docView') and not calls,
       'editing a long text: shorten it (no button): ' + fe)
    page.select_option('#tgtSel', 'en')

    # ================= the history: the welcome window turns it on
    page.click('#settingsBtn'); page.wait_for_selector('#settingsView:not([hidden])')
    page.click('#openWelcomeBtn')
    page.wait_for_selector('#welcomeView:not([hidden])')
    ok(page.is_visible('#welcomeHistory') and not page.is_checked('#welcomeHistory') and 'Вести историю переводов' in page.inner_text('#welcomeHistoryRow'),
       'the welcome window shows «Вести историю переводов» (off)')
    page.check('#welcomeHistory')
    ok(wait(lambda: state()['settings']['history'] is True, 10), 'history in config.json')
    page.screenshot(path=os.path.join(shots, '2-welcome-history.png'))
    page.click('#welcomeStart')
    page.wait_for_selector('#welcomeView', state='hidden')
    ok(page.is_visible('#historyBtn') and page.inner_text('#historyCount') == '', 'the «История» button appears (empty)')

    # a translation of the main window → an entry
    page.fill('#src', SHORT)
    calls.clear()
    page.click('#goBtn')
    page.wait_for_selector('.card:not(.pending)')
    page.wait_for_selector('#goBtn:not([hidden])', timeout=20000)
    ok(wait(lambda: len(history_files()) == 1 and page.inner_text('#historyCount') == '1', 15), 'a translation → an entry in data/history, the counter: 1')
    e = json.load(open(history_files()[0], encoding='utf-8'))
    ok(e['kind'] == 'text' and e['text'] == SHORT and e['src_lang'] == 'ru' and e['tgt_lang'] == 'en' and e['ctx'] == 'научная статья'
       and e['variants'] and all(v['text'].startswith('EN[') for v in e['variants']), 'the entry: text, languages, context, %d variants' % len(e.get('variants', [])))
    # a document → an entry with its pages
    page.fill('#src', LONG)
    page.click('#goBtn')
    page.wait_for_selector('#docView:not([hidden]) .doc-page')
    ok(wait(lambda: len(history_files()) == 2, 40), 'the translated document → a second entry')
    page.wait_for_selector('#docTransBtn:not([hidden])')
    page.click('#closeDocBtn')

    # the list
    page.click('#historyBtn')
    page.wait_for_selector('#historyView:not([hidden]) .item')
    items = page.locator('#historyList .item')
    m0, m1 = items.nth(0).locator('.meta').inner_text(), items.nth(1).locator('.meta').inner_text()
    ok(items.count() == 2 and 'Текст из поля' in m0 and '2 страницы' in m0 and 'русский → английский' in m1 and items.nth(1).locator('.src').inner_text() == SHORT
       and page.inner_text('#historyInfo') == '2 записи' and page.inner_text('#historyNote') == '',
       'the list: the document first (name, pages), then the text; «2 записи»: %r | %r' % (m0, m1))
    # 1.5 (the author's request of 07.12.2026): where the history lies — the folder (full path) and the file of each entry
    hd = page.inner_text('#historyDir')
    files = sorted(os.path.basename(f) for f in history_files())
    shown = sorted(page.eval_on_selector_all('#historyList .item .hist-file', 'es => es.map(e => e.textContent)'))
    tip = page.locator('#historyList .item .hist-file').nth(0).get_attribute('title') or ''
    ok(os.path.join(ROOT, 'data', 'history') in hd and 'по файлу на запись, последние 300' in hd
       and page.locator('#historyDir button', has_text='Открыть папку').count() == 1
       and shown == files and os.path.join(ROOT, 'data', 'history') + '/' in tip,
       '1.5: the folder of the history (full path, «Открыть папку») and the file of each entry: %r %s' % (hd, shown))
    page.screenshot(path=os.path.join(shots, '3-history.png'))
    items.nth(1).locator('button', has_text='Все варианты').click()
    ok(wait(lambda: items.nth(1).locator('.vars .var').count() >= 1, 10) and 'Нейтральный' in items.nth(1).locator('.vars').inner_text(),
       '«Все варианты»: the variants with their styles: ' + items.nth(1).locator('.vars').inner_text()[:80])
    page.fill('#historySearch', 'короткий')
    ok(wait(lambda: page.locator('#historyList .item').count() == 1 and page.inner_text('#historyInfo') == 'Найдено: 1 из 2', 10)
       and page.locator('#historyList .item mark').count() >= 1, 'the search finds the text, marks the word')
    page.fill('#historySearch', '')
    ok(wait(lambda: page.locator('#historyList .item').count() == 2, 10), 'an empty search: all again')

    # «Открыть»: the document with its translation, no model
    calls.clear()
    page.locator('#historyList .item').nth(0).locator('button', has_text='Открыть').click()
    page.wait_for_selector('#docView:not([hidden]) .doc-page')
    tg = page.locator('.doc-page .doc-tgt')
    ok(page.inner_text('#docName') == 'Текст из поля' and tg.count() == 2 and tg.nth(1).inner_text().startswith('EN[') and not calls
       and 'Документ из истории' in page.inner_text('#docNote') and page.is_enabled('#docSaveBtn'),
       '«Открыть»: the pages and their translation, no model; it can be saved: ' + page.inner_text('#docNote'))
    page.click('#closeDocBtn')

    # «Перевести снова»: the text, the languages and the context come back, a new translation (a new entry)
    page.select_option('#srcSel', 'de'); page.fill('#ctx', ''); page.fill('#src', 'anders')
    page.click('#historyBtn'); page.wait_for_selector('#historyView:not([hidden]) .item')
    calls.clear()
    page.locator('#historyList .item').nth(1).locator('button', has_text='Перевести снова').click()
    page.wait_for_selector('#resultsView:not([hidden])')
    ok(wait(lambda: page.input_value('#src') == SHORT and page.input_value('#srcSel') == 'ru' and page.input_value('#tgtSel') == 'en'
            and page.input_value('#ctx') == 'научная статья' and calls, 10), '«Перевести снова»: text, languages, context — and a translation')
    page.wait_for_selector('#goBtn:not([hidden])', timeout=20000)
    ok(wait(lambda: len(history_files()) == 3, 15), 'a new entry: 3')

    # the bin deletes one; «Стереть всё» asks once more
    page.click('#historyBtn'); page.wait_for_selector('#historyView:not([hidden]) .item')
    page.locator('#historyList .item').nth(0).locator('.meta button.icon').click()
    ok(wait(lambda: page.locator('#historyList .item').count() == 2 and len(history_files()) == 2, 10), 'the bin deletes an entry')
    page.click('#historyClearBtn')
    ok(page.inner_text('#historyClearBtn') == 'Стереть всё? Нажмите ещё раз' and len(history_files()) == 2, '«Стереть всё» asks once more')
    page.click('#historyClearBtn')
    ok(wait(lambda: not history_files() and page.locator('#historyList .item').count() == 0, 10)
       and 'Пока пусто' in page.inner_text('#historyList') and page.is_hidden('#historyClearBtn'), '«Стереть всё»: the files are gone')
    # turned off and empty: the button goes; the list says it is off
    page.click('#settingsBtn'); page.wait_for_selector('#settingsView:not([hidden])')
    page.uncheck('#setHistory')
    ok(wait(lambda: state()['settings']['history'] is False and page.is_hidden('#historyBtn'), 10), 'history off and empty: no «История» button')
    page.fill('#src', SHORT); page.click('#closeSettingsBtn')
    page.click('#goBtn'); page.wait_for_selector('#goBtn:not([hidden])', timeout=20000); page.wait_for_timeout(800)
    ok(not history_files(), 'history off: a translation is not recorded')
    ok(not errs, 'no page errors: %s' % errs[:3])
    b.close()
print('FAILS:', sum(1 for x in res if x.startswith('FAIL')), 'of', len(res))
