# 1.6 (the author's request of 14.12.2026, decisions of 15.12.2026): custom conversation settings — the instruction and
# the parameters of «Спросить модель» from a text file next to the model (models/dialog.txt for all models,
# models/<the model's file>.dialog.txt for one; Settings → «Свои настройки разговора», off by default).
#   - off (by default): no checkbox ticked, no file, the question goes with the automatic instruction (ASK.system),
#     the temperature and «Ответы» of Settings;
#   - the checkbox without a file opens the editor with the template; «Назад» without saving leaves neither a file nor
#     the setting; «Сохранить» writes models/dialog.txt and turns it on (config.json); Settings show the file and switch
#     off the temperature and «Ответы»; above the conversation — the file in use;
#   - the template is exactly the automatic settings: for the five interface languages and the three kinds of answers
#     dialogParse(dialogTemplate(…)) gives the instruction, the voice addition, the parameters and the answer limit
#     that the program uses without a file; its lines are at most 78 characters;
#   - a file written by hand (Notepad: a byte order mark, \r\n): its sections word for word and in order (lines of a
#     paragraph joined, list items kept), the example conversation as the first turns, the parameters (a comma for the
#     decimal point, min_p, seed), a wrong parameter shown above the conversation and in the editor; the voice section
#     and its own limit only for a spoken question;
#   - the model's own file wins over dialog.txt; the editor edits it («Только для модели …»), «Удалить файл» (two
#     presses) brings dialog.txt back;
#   - the editor: «Загрузить файл…» (UTF-16 with a byte order mark), «Шаблон» and «Назад» over unsaved changes ask for a
#     second press, the scope does not change over unsaved changes, more than 64 KB is not saved, Ctrl+S saves;
#   - unticked: the automatic settings again (the files stay); the phone (Android): nothing wider than the screen, no
#     folder button and no path.
# Usage: e2e_dialog.py <work> <ui_url> <root>
import sys, json, os, re, time, codecs
from playwright.sync_api import sync_playwright
W, URL, ROOT = sys.argv[1], sys.argv[2].rstrip('/'), sys.argv[3]
MODELS = os.path.join(ROOT, 'models')
shots = os.path.join(W, 'shots', 'dialog'); os.makedirs(shots, exist_ok=True)
res = []
def ok(c, m): res.append(('OK  ' if c else 'FAIL') + ' ' + m); print(res[-1], flush=True)
norm = lambda s: re.sub(r'\s+', ' ', s or '').strip()

calls = []
def sse(text):
    body = 'data: ' + json.dumps({'choices': [{'delta': {'content': text}}]}) + '\n\n'
    body += 'data: ' + json.dumps({'choices': [{'delta': {}, 'finish_reason': 'stop'}], 'timings': {'predicted_per_second': 9.0}}) + '\n\ndata: [DONE]\n\n'
    return body
def reply(route):
    calls.append(json.loads(route.request.post_data))
    route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse('Ответ модели.'))

def wait(fn, timeout=20):
    t0 = time.time()
    while time.time() - t0 < timeout:
        try:
            if fn(): return True
        except Exception: pass
        page.wait_for_timeout(150)
    return False

def ask(q):
    n = len(calls)
    page.fill('#askInput', q); page.press('#askInput', 'Enter')
    wait(lambda: len(calls) > n and not page.evaluate('!!askCtl'))
    return calls[-1] if len(calls) > n else None

def system_of(body):
    m = body['messages'][0]
    return m['content'] if m['role'] == 'system' else ''

def file(name):
    p = os.path.join(MODELS, name)
    return open(p, 'rb').read() if os.path.exists(p) else None

def settings():
    page.click('#settingsBtn'); page.wait_for_selector('#settingsView', state='visible')

with sync_playwright() as pw:
    b = pw.chromium.launch()
    ctx = b.new_context(viewport={'width': 1280, 'height': 900}, locale='ru-RU')
    ctx.add_init_script("try { sessionStorage.setItem('tdoc.window', '1'); sessionStorage.setItem('tdoc.welcome', 'done') } catch (e) {}")
    page = ctx.new_page(); errs = []
    page.on('pageerror', lambda e: errs.append(str(e)))
    page.route('**/v1/chat/completions', reply)
    page.goto(URL + '/'); page.wait_for_selector('body[data-model="ready"]', timeout=30000)
    own = page.evaluate("STATE.dialog && STATE.dialog.own && STATE.dialog.own.name")
    am = page.evaluate("(STATE.models.find(m => m.id === STATE.active_model) || {}).file")
    ok(bool(own) and own == re.sub(r'\.gguf$', '', am) + '.dialog.txt', "the model's own file: %s (the model %s)" % (own, am))

    # ================= off by default
    settings()
    ok(page.is_visible('#dialogRow') and not page.is_checked('#setDialog') and page.is_hidden('#dialogEditBtn')
       and page.is_enabled('#setTemp') and page.evaluate("[...$('#ansSeg').children].every(b => !b.disabled)"),
       'Settings: «Свои настройки разговора» unticked by default, «Изменить…» hidden, the temperature and «Ответы» work')
    ok(file('dialog.txt') is None and file(own) is None and page.is_hidden('#askDialogNote'), 'no files, no line above the conversation')
    page.click('#closeSettingsBtn')
    body = ask('Как перевести «beam»?')
    auto = page.evaluate('ASK.system')
    ok(body and system_of(body) == auto and body['temperature'] == 0.6 and body['top_k'] == 64 and body['max_tokens'] == 1024
       and 'seed' not in body and 'min_p' not in body, 'off: the automatic instruction and parameters (%s…)' % auto[:40])

    # ================= the checkbox without a file: the editor with the template; «Назад» — nothing changes
    settings()
    page.click('#setDialog')
    page.wait_for_selector('#dialogView', state='visible')
    tpl = page.input_value('#dialogText')
    ok(tpl.startswith('# Ttranslator — настройки разговора с моделью') and page.is_visible('#dialogNew') and 'Файла ещё нет' in page.inner_text('#dialogNew')
       and page.is_checked('#dialogScopeCommon') and page.is_visible('#dialogScopeOwnRow') and own in page.inner_text('#dialogScopeOwnText'),
       'the checkbox without a file: the editor «Настройки разговора» with the template, «для всех моделей» chosen')
    ok(file('dialog.txt') is None and page.evaluate('SETTINGS.dialog_file') is False, 'nothing is written before «Сохранить»')
    ok(page.is_visible('#dialogFolderBtn') and 'Папка:' in page.inner_text('#dialogPath'), 'the computer: «Открыть папку» and the folder')
    info = page.inner_text('#dialogInfo')
    ok('Инструкция: слов —' in info and 'голосом' in info and 'параметров: 5' in info, 'under the field: the instruction, the voice addition, 5 parameters: %s' % info.replace('\n', ' | '))
    page.click('#closeDialogBtn')
    page.wait_for_selector('#settingsView', state='visible')
    ok(not page.is_checked('#setDialog') and file('dialog.txt') is None and page.evaluate('SETTINGS.dialog_file') is False,
       '«Назад» without saving: no file, the checkbox stays unticked')

    # ================= save the template: the file, the setting, the Settings row
    page.click('#setDialog'); page.wait_for_selector('#dialogView', state='visible')
    page.click('#dialogSaveBtn')
    ok(wait(lambda: file('dialog.txt') is not None and page.evaluate('SETTINGS.dialog_file') is True), '«Сохранить»: models/dialog.txt and the setting')
    ok(file('dialog.txt') == tpl.encode('utf-8'), 'the file is the template as it was (UTF-8, \\n on Linux)')
    cfg = json.load(open(os.path.join(ROOT, 'config.json'), encoding='utf-8'))
    ok(cfg.get('dialog_file') is True, 'config.json: "dialog_file": true')
    ok(page.is_hidden('#dialogNew') and 'Сохранено: dialog.txt' in page.inner_text('#toast'), 'saved: the hint «Файла ещё нет» is gone, the toast names the file')
    page.click('#closeDialogBtn'); page.wait_for_selector('#settingsView', state='visible')
    wait(lambda: 'dialog.txt' in page.inner_text('#dialogSetNote'))
    ok(page.is_checked('#setDialog') and page.is_visible('#dialogEditBtn') and 'По файлу dialog.txt — для всех моделей' in page.inner_text('#dialogSetNote')
       and page.is_disabled('#setTemp') and page.evaluate("[...$('#ansSeg').children].every(b => b.disabled)"),
       'Settings: ticked, «Изменить…», «по файлу dialog.txt — для всех моделей»; the temperature and «Ответы» are off')
    page.screenshot(path=os.path.join(shots, 'settings.png'))
    page.click('#closeSettingsBtn')
    body = ask('Что значит «waist»?')
    ok(body and norm(system_of(body)) == norm(auto) and body['temperature'] == 0.6 and body['top_p'] == 0.95 and body['top_k'] == 64
       and body['repeat_penalty'] == 1.0 and body['max_tokens'] == 1024 and len(body['messages']) == 2 + 2 * 1,
       'the template without changes: the same instruction and parameters as without the file')
    ok(page.is_visible('#askDialogNote') and 'Свои настройки разговора: dialog.txt' in page.inner_text('#askDialogNote')
       and 'warn' not in page.get_attribute('#askDialogNote', 'class').split(), 'above the conversation: «Свои настройки разговора: dialog.txt»')

    # ================= the template = the automatic settings, five languages, three kinds of answers
    r = page.evaluate("""() => {
      const keep = { a: SETTINGS.chat_answers, t: SETTINGS.chat_temperature }, bad = [], long = [];
      const n = (s) => (s || '').replace(/\\s+/g, ' ').trim();
      for (const lang of ['ru', 'en', 'de', 'es', 'zh']) for (const a of ['short', 'normal', 'detailed']) for (const temp of [0.6, 0.3]) {
        SETTINGS.chat_answers = a; SETTINGS.chat_temperature = temp;
        const text = dialogTemplate(lang, lang === 'de' ? 'Gemma 4 E2B · Q4_0' : ''), p = dialogParse(text), D = dialogConfig(p);
        const same = n(D.system) === n(askSystem()) && n(p.voice) === n(ASK_VOICE) && D.maxTokens === askMaxTokens()
          && JSON.stringify(D.sampling) === JSON.stringify(askSampling()) && !p.examples.length && !p.problems.length && D.seed === undefined;
        if (!same) bad.push(lang + '/' + a + '/' + temp + ': ' + JSON.stringify({ s: D.system.slice(0, 60), pr: p.problems, smp: D.sampling, m: D.maxTokens }));
        if (lang !== 'zh') for (const l of text.split('\\n')) if (l.length > 78) long.push(lang + ': ' + l);
      }
      SETTINGS.chat_answers = keep.a; SETTINGS.chat_temperature = keep.t;
      const de = dialogTemplate('de', 'Gemma 4 E2B · Q4_0');
      return { bad, long: long.slice(0, 3), de: de.split('\\n').slice(0, 2), sec: ['en', 'de', 'es', 'zh'].map(l => (dialogTemplate(l, '').match(/^\\[.+\\]$/gm) || []).join(' ')) }; }""")
    ok(not r['bad'], 'the template gives the automatic settings in 5 languages × 3 kinds of answers × 2 temperatures: %s' % r['bad'][:2])
    ok(not r['long'], 'the lines of the template are at most 78 characters: %s' % r['long'])
    ok(r['de'][0].startswith('# Ttranslator – Einstellungen') and 'Gemma 4 E2B · Q4_0' in r['de'][1], 'the template of a model names it: %s' % r['de'])
    ok('[Voice]' in r['sec'][0] and '[Per Stimme]' in r['sec'][1] and '[Por voz]' in r['sec'][2] and '[语音]' in r['sec'][3], 'section names in the language of the interface: %s' % r['sec'])

    # ================= a file written by hand (Notepad: a byte order mark and \r\n)
    hand = '\n'.join([
        '# мой файл', '[Кто ты]', 'Тебя зовут Тэя.', 'Ты помощник.', '', '[Собеседник]', 'Обращайся ко мне на «вы».',
        '- первое', '- второе', '', '[Голосом]', 'Коротко.', '', '[Пример разговора]', 'Вопрос: Как дела?', 'Ответ: Хорошо,',
        'спасибо.', '', '[Параметры]', 'temperature = 0,3', 'top_k = 20', 'min_p = 0.05', 'max_tokens = 300',
        'max_tokens_voice = 150', 'seed = 7', 'tempo = 1', ''])
    open(os.path.join(MODELS, 'dialog.txt'), 'wb').write(codecs.BOM_UTF8 + hand.replace('\n', '\r\n').encode('utf-8'))
    body = ask('А как сказать «перетяжка»?')
    msgs = body['messages'] if body else []
    ok(body and system_of(body) == 'Тебя зовут Тэя. Ты помощник.\n\nОбращайся ко мне на «вы».\n- первое\n- второе',
       'sections word for word and in order: lines of a paragraph joined, list items kept: %r' % (system_of(body) if body else None))
    ok(len(msgs) >= 4 and msgs[1] == {'role': 'user', 'content': 'Как дела?'} and msgs[2] == {'role': 'assistant', 'content': 'Хорошо, спасибо.'}
       and msgs[-1]['content'] == 'А как сказать «перетяжка»?', 'the example conversation — the first turns, the question last')
    ok(body and body['temperature'] == 0.3 and body['top_k'] == 20 and body.get('min_p') == 0.05 and body['top_p'] == 0.95
       and body['repeat_penalty'] == 1.0 and body['max_tokens'] == 300 and body.get('seed') == 7,
       'the parameters of the file: temperature 0,3 → 0.3, top_k, min_p, max_tokens, seed; the others as the program sets them')
    ok('Коротко.' not in json.dumps(body, ensure_ascii=False), 'a question in text: no voice addition')
    note = page.inner_text('#askDialogNote')
    ok('warn' in page.get_attribute('#askDialogNote', 'class').split() and 'строка 26: неизвестный параметр «tempo»' in note,
       'above the conversation: the wrong parameter with its line: %s' % note)
    v = page.evaluate("""() => { const D = dialogConfig(dialogParse(%s)); const r = askMessages(4096, 0, true, D);
      return { system: r.messages[0].content, max: r.maxTokens, text: askMessages(4096, 0, false, D).maxTokens }; }""" % json.dumps(hand))
    ok(v['system'].endswith('- второе\n\nКоротко.') and v['max'] == 150 and v['text'] == 300, 'a spoken question: the voice section added, its own limit 150 (text: 300)')
    r = page.evaluate("""() => dialogParse('[Параметры]\\ntemperature = 3\\ntop_k = 2.5\\nseed: x\\nfoo\\n[Examples]\\nAnswer: no question\\nQuestion: q only\\n').problems.map(p => p.n + ' ' + p.m)""")
    ok(len(r) == 6 and 'от 0 до 2' in r[0] and 'целое' in r[1] and 'не число' in r[2] and '«имя = число»' in r[3] and 'ответ без вопроса' in r[4] and 'вопрос без ответа' in r[5],
       'what is wrong in a file, with line numbers: %s' % r)

    # ================= the model's own file wins; the editor edits it; «Удалить файл» brings dialog.txt back
    open(os.path.join(MODELS, own), 'w', encoding='utf-8').write('[Кто ты]\nСвой файл модели.\n')
    page.evaluate('refreshState()'); wait(lambda: page.evaluate("STATE.dialog.active") == 'own')
    body = ask('Кто ты?')
    ok(body and system_of(body) == 'Свой файл модели.' and body['temperature'] == 0.6 and 'seed' not in body,
       "the model's own file wins over dialog.txt (its own parameters: the program's)")
    ok(own in page.inner_text('#askDialogNote'), 'above the conversation: the file of the model')
    settings()
    ok('только для модели' in page.inner_text('#dialogSetNote') and own in page.inner_text('#dialogSetNote'), 'Settings: «по файлу … — только для модели …»')
    page.click('#dialogEditBtn'); page.wait_for_selector('#dialogView', state='visible')
    ok(page.is_checked('#dialogScopeOwn') and page.input_value('#dialogText') == '[Кто ты]\nСвой файл модели.\n' and page.is_visible('#dialogDelBtn'),
       "the editor opens the model's own file, «Удалить файл» is there")
    page.click('#dialogDelBtn')
    ok(page.is_visible('#dialogHint') and 'ещё раз' in page.inner_text('#dialogHint') and file(own) is not None, '«Удалить файл»: the first press only asks')
    page.click('#dialogDelBtn')
    ok(wait(lambda: file(own) is None and page.is_checked('#dialogScopeCommon') and 'Тебя зовут Тэя.' in page.input_value('#dialogText')),
       'the second press deletes it: back to dialog.txt in the editor')

    # ================= the editor: unsaved changes, «Шаблон», scope, «Загрузить файл…», limits, Ctrl+S
    page.fill('#dialogText', '[Кто ты]\nЧерновик.\n')
    page.click('#dialogScopeOwn')
    ok(page.is_checked('#dialogScopeCommon') and 'не сохранены' in page.inner_text('#dialogHint'), 'unsaved changes: the scope stays, a hint')
    page.click('#dialogTplBtn')
    v = page.input_value('#dialogText'); h = page.inner_text('#dialogHint')
    ok(v == '[Кто ты]\nЧерновик.\n' and 'ещё раз' in h, '«Шаблон» over unsaved changes: the first press only asks: %r / %r' % (v[:30], h))
    page.click('#dialogTplBtn')
    ok(page.input_value('#dialogText').startswith('# Ttranslator'), 'the second press puts the template in')
    u16 = os.path.join(W, 'dialog-utf16.txt')
    open(u16, 'wb').write(codecs.BOM_UTF16_LE + '[Кто ты]\r\nЗагружено из файла.\r\n'.encode('utf-16-le'))
    page.set_input_files('#dialogImportFile', u16)
    ok(wait(lambda: page.input_value('#dialogText') == '[Кто ты]\nЗагружено из файла.\n') and 'Загружен файл dialog-utf16.txt' in page.inner_text('#dialogHint'),
       '«Загрузить файл…»: UTF-16 with a byte order mark, the text in the field, saved only on «Сохранить»')
    ok(file('dialog.txt').startswith(codecs.BOM_UTF8), 'the file on disk is still the old one')
    page.focus('#dialogText'); page.keyboard.press('Control+s')
    ok(wait(lambda: file('dialog.txt') == '[Кто ты]\nЗагружено из файла.\n'.encode('utf-8')), 'Ctrl+S saves (UTF-8)')
    page.fill('#dialogText', '[Параметры]\nfoo = 1\n')
    ok(wait(lambda: 'неизвестный параметр «foo»' in page.inner_text('#dialogInfo')) and 'Инструкции нет' in page.inner_text('#dialogInfo'),
       'under the field: what is wrong, and that there is no instruction')
    page.evaluate("$('#dialogText').value = 'x'.repeat(70000)")
    page.click('#dialogSaveBtn')
    ok('64 КБ' in page.inner_text('#dialogHint') and file('dialog.txt') == '[Кто ты]\nЗагружено из файла.\n'.encode('utf-8'), 'more than 64 KB: not saved')
    page.fill('#dialogText', '[Кто ты]\nЕщё черновик.\n')
    page.click('#closeDialogBtn')
    ok(page.is_visible('#dialogView') and 'ещё раз' in page.inner_text('#dialogHint'), '«Назад» over unsaved changes: the first press only asks')
    page.click('#closeDialogBtn')
    ok(page.is_visible('#settingsView') and page.is_hidden('#dialogView'), 'the second press goes back to Settings without saving')

    # ================= the line above the conversation opens the editor; «Назад» of the phone closes it
    page.click('#closeSettingsBtn')
    page.click('#askDialogNote button')
    page.wait_for_selector('#dialogView', state='visible')
    ok(page.evaluate('window.ttwBack()') is True and page.is_hidden('#dialogView') and page.is_visible('#resultsView'),
       '«Изменить…» above the conversation opens the editor; «Назад» (ttwBack) goes back to the work window')

    # ================= unticked: the automatic settings again, the files stay
    settings(); page.click('#setDialog')
    ok(wait(lambda: page.evaluate('SETTINGS.dialog_file') is False and page.is_enabled('#setTemp')), 'unticked: off, the temperature works again')
    page.click('#closeSettingsBtn')
    body = ask('И снова вопрос?')
    ok(body and system_of(body) == auto and body['temperature'] == 0.6 and page.is_hidden('#askDialogNote') and file('dialog.txt') is not None,
       'off: the automatic instruction again, the file stays, no line above the conversation')
    ok(not errs, 'no page errors: %s' % errs[:3])
    b.close()

    # ================= the phone (Android): nothing wider than the screen, no folder
    b = pw.chromium.launch()
    ctx = b.new_context(viewport={'width': 412, 'height': 915}, device_scale_factor=2.625, is_mobile=True, has_touch=True)
    ctx.add_init_script("""window.ttwPlatform = 'android';
      window.ttwSaveFile = (n) => Promise.resolve({path: n}); window.ttwOpenExternal = () => Promise.resolve({}); window.ttwClose = () => Promise.resolve({});
      try { sessionStorage.setItem('tdoc.window', '1'); sessionStorage.setItem('tdoc.welcome', 'done') } catch (e) {}""")
    page = ctx.new_page(); errs = []
    page.on('pageerror', lambda e: errs.append(str(e)))
    page.goto(URL + '/'); page.wait_for_selector('body[data-model="ready"]', timeout=30000)
    page.evaluate("openDialogEditor({ from: 'settings' })")
    page.wait_for_selector('#dialogView', state='visible')
    wide = page.evaluate("""() => [...document.querySelectorAll('#dialogView *')].filter(e => e.getClientRects().length
      && e.getBoundingClientRect().right > document.documentElement.clientWidth + 0.5).map(e => e.id || e.tagName.toLowerCase()).slice(0, 6)""")
    ok(not wide, 'the phone: nothing in the editor is wider than the screen: %s' % wide)
    ok(page.is_hidden('#dialogFolderBtn') and page.inner_text('#dialogPath') == '', 'Android: no «Открыть папку», no path')
    page.screenshot(path=os.path.join(shots, 'phone.png'))
    ok(not errs, 'the phone: no page errors: %s' % errs[:3])
    b.close()

print('\n'.join(res))
print('FAILS:', sum(1 for x in res if x.startswith('FAIL')), 'of', len(res))
