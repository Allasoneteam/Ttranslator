# 1.5 (the author's choice of 02.12.2026, "option A"): reading aloud with the voice kept in memory — ttranslator-tts
# (source/tts) with the real sherpa-onnx library and the voices of the mirror:
#   - the first phrase starts the program (the log: «loaded»); the next phrases, and other languages of Supertonic,
#     use the same program (no second «loaded»), each faster than the first one;
#   - /api/state tts.loaded names the voice; the menu ⏏ «Память» has «Выгрузить голос Supertonic»: the program ends,
#     the next phrase loads the voice again;
#   - English names in a Russian text: «Я пишу на Python и C++.» — four pieces (ru en ru en) joined into one WAV;
#   - a phrase the window stops waiting for: the program keeps its voice and reads the next phrase;
#   - after the idle time (TDOC_TTS_IDLE) the voice leaves the memory by itself;
#   - another voice (the Piper voice Dmitri for Russian) — another program; deleting it while loaded ends the program;
#   - every answer came whole (the hash line after the speech; 03.12.2026 on Windows the output was in text mode and
#     the speech came with noise);
#   - a broken program: sherpa-onnx-offline-tts reads the phrase (the log says why).
# Usage: e2e_v15_voice.py <work> <ui_url> <root>   (a ready launcher started with TDOC_TTS_URL,
#        TDOC_TEST_VOICES=voices13.json and TDOC_TTS_IDLE; ttranslator-tts-linux in its folder)
import io, json, os, re, sys, time, urllib.error, urllib.request, wave
from playwright.sync_api import sync_playwright
S, URL, ROOT = sys.argv[1], sys.argv[2].rstrip('/'), sys.argv[3]
IDLE = int(os.environ.get('TDOC_TTS_IDLE_TEST', '8'))
shots = os.path.join(S, 'shots', 'v15voice'); os.makedirs(shots, exist_ok=True)
LOG = os.path.join(ROOT, 'data', 'logs', 'launcher.log')
PROG = os.path.join(ROOT, 'ttranslator-tts-linux')
res = []
def ok(c, m): res.append(('OK  ' if c else 'FAIL') + ' ' + m); print(res[-1], flush=True)
def state(): return json.load(urllib.request.urlopen(URL + '/api/state'))
def post(path, body, timeout=120):
    req = urllib.request.Request(URL + path, data=json.dumps(body).encode(), method='POST',
                                 headers={'Content-Type': 'application/json', 'Origin': URL})
    try:
        r = urllib.request.urlopen(req, timeout=timeout)
        return r.status, r.headers.get('X-Voice', ''), r.read()
    except urllib.error.HTTPError as e:
        return e.code, '', e.read()
def delete(path):
    req = urllib.request.Request(URL + path, method='DELETE', headers={'Origin': URL})
    try: return urllib.request.urlopen(req, timeout=60).status
    except urllib.error.HTTPError as e: return e.code
def tts(text, lang, timeout=120):
    t0 = time.time(); st, voice, b = post('/api/tts', {'lang': lang, 'text': text, 'speed': 1}, timeout)
    return st, voice, b, time.time() - t0
def seconds(b):
    try:
        with wave.open(io.BytesIO(b)) as w: return w.getnframes() / w.getframerate()
    except Exception: return 0
def log(): return open(LOG, encoding='utf-8', errors='replace').read()
def count(s): return log().count(s)
def programs():   # running ttranslator-tts-linux: by /proc/*/exe (pgrep -f would find the shell too)
    pids = []
    for p in os.listdir('/proc'):
        if p.isdigit():
            try:
                if os.path.basename(os.readlink('/proc/%s/exe' % p)) == 'ttranslator-tts-linux': pids.append(int(p))
            except OSError: pass
    return pids
def rss_mb(pid):
    try:
        for l in open('/proc/%d/status' % pid):
            if l.startswith('VmRSS:'): return int(l.split()[1]) // 1024
    except OSError: pass
    return 0
def wait(cond, secs):
    end = time.time() + secs
    while time.time() < end:
        try:
            if cond(): return True
        except Exception: pass
        time.sleep(0.3)
    return False
def wait_download(vid, secs=600):
    def done():
        st = state()['tts']
        v = [x for x in st['voices'] if x['id'] == vid][0]
        return v['present'] and not st['download']['active']
    return wait(done, secs)

ok(os.path.exists(PROG), 'ttranslator-tts-linux is in the program folder')
# ---------------------------------------------------------------- Supertonic: one program for the phrases
st, _, b = post('/api/voice', {'id': 'supertonic-ru'})
ok(st == 200 and wait_download('supertonic-ru'), 'Supertonic 3 and sherpa-onnx downloaded from the mirror')
ok(state()['tts'].get('loaded') == '' and not programs(), 'no voice in memory before the first phrase')
st1, v1, b1, t1 = tts('Первая фраза: голос загружается один раз.', 'ru')
ok(st1 == 200 and v1 == 'supertonic-ru' and seconds(b1) > 1, 'the first phrase: %s %s, %.1f s of speech in %.2f s' % (st1, v1, seconds(b1), t1))
ok(count('tts program: supertonic-ru loaded') == 1 and '(in memory)' in log(), 'the log: the program loaded the voice and read the phrase')
pids = programs()
ok(len(pids) == 1 and state()['tts']['loaded'] == 'supertonic-ru', 'one program, /api/state names the voice: %s %s' % (pids, state()['tts']['loaded']))
st2, v2, b2, t2 = tts('Вторая фраза звучит без загрузки голоса.', 'ru')
st3, v3, b3, t3 = tts('And the same program reads English, too.', 'en')
ok(st2 == 200 and st3 == 200 and v3 == 'supertonic-en' and programs() == pids and count(' loaded in ') == 1,
   'the next phrases and another language — the same program (%s), no second loading' % programs())
ok(t2 < t1 and t3 < t1 + 0.5, 'later phrases are faster than the first: %.2f s, %.2f s after %.2f s' % (t2, t3, t1))
print('RSS of the program with Supertonic: %d MB' % rss_mb(pids[0]) if pids else 'no program', flush=True)
# English names: pieces joined into one WAV
n0 = count('pieces (ru en ru en)')
st4, v4, b4, t4 = tts('Я пишу на Python и C++.', 'ru')
ok(st4 == 200 and count('pieces (ru en ru en)') == n0 + 1 and 0.8 < seconds(b4) < 8,
   'English names: four pieces (ru en ru en), one WAV of %.1f s in %.2f s' % (seconds(b4), t4))
with open(os.path.join(shots, 'python-cpp.wav'), 'wb') as f: f.write(b4)
# a phrase the window no longer waits for: the program finishes it and keeps the voice
try: post('/api/tts', {'lang': 'ru', 'text': 'Длинная фраза, которую окно перестаёт ждать почти сразу, а программа всё равно дочитывает её до конца.', 'speed': 1}, timeout=0.3)
except Exception: pass
st5, _, b5, t5 = tts('После неё — следующая фраза.', 'ru')
ok(st5 == 200 and seconds(b5) > 0.5 and programs() == pids and count(' loaded in ') == 1 and 'tts program stopped' not in log(),
   'after a phrase the window stopped waiting for, the same program reads the next one (%.2f s)' % t5)

# ---------------------------------------------------------------- the menu «Память»: unload the voice
with sync_playwright() as pw:
    br = pw.chromium.launch()
    ctx = br.new_context(viewport={'width': 1280, 'height': 860}, locale='ru-RU')
    ctx.add_init_script("try { sessionStorage.setItem('tdoc.window', '1'); sessionStorage.setItem('tdoc.welcome', 'done') } catch (e) {}")
    page = ctx.new_page(); errs = []
    page.on('pageerror', lambda e: errs.append(str(e)))
    page.goto(URL + '/'); page.wait_for_selector('body[data-model="ready"]', timeout=20000)
    page.evaluate('refreshState()')
    page.wait_for_function("STATE && STATE.tts && STATE.tts.loaded === 'supertonic-ru'", timeout=10000)
    page.wait_for_function("document.querySelector('#unloadBtn').title.includes('голос')", timeout=10000)
    ok('голос для чтения вслух' in page.get_attribute('#unloadBtn', 'title'), '⏏: «Память: модель и голос для чтения вслух…»')
    page.click('#unloadBtn')
    item = page.locator('#popMenu button.mi', has_text='Выгрузить голос Supertonic')
    ok(item.count() == 1 and page.locator('#popMenu button.mi', has_text='Выгрузить модель из памяти').count() == 1,
       'the menu «Память»: «Выгрузить модель из памяти» and «Выгрузить голос Supertonic»')
    page.screenshot(path=os.path.join(shots, '1-memory-menu.png'))
    item.first.click()
    ok(wait(lambda: not programs() and state()['tts']['loaded'] == '', 10), '«Выгрузить голос»: the program ends, no voice in memory')
    ok('tts program stopped (the menu «Память»)' in log(), 'the log says why')
    page.wait_for_function("STATE && STATE.tts && STATE.tts.loaded === ''", timeout=10000)
    page.click('#unloadBtn')
    page.wait_for_timeout(300)
    ok(page.locator('#popMenu').is_hidden() or not page.locator('#popMenu button.mi', has_text='Выгрузить голос').count(),
       'without a voice in memory ⏏ unloads the model at once, as before')
    page.wait_for_function("document.body.dataset.model === 'unloaded'", timeout=20000)
    page.click('#unloadBtn')   # load the model again
    page.wait_for_selector('body[data-model="ready"]', timeout=60000)
    ok(not errs, 'no page errors: %s' % errs[:3])
    br.close()

st6, _, b6, t6 = tts('Голос загружается снова.', 'ru')
ok(st6 == 200 and count(' loaded in ') == 2 and len(programs()) == 1, 'the next phrase loads the voice again (%.2f s)' % t6)
# ---------------------------------------------------------------- the idle time
ok(wait(lambda: not programs() and state()['tts']['loaded'] == '', IDLE + 10), 'after %d s without a phrase the voice leaves the memory' % IDLE)
ok('s without a phrase): supertonic-ru leaves the memory' in log(), 'the log: «… without a phrase»')

# ---------------------------------------------------------------- another voice; deleting it while loaded
st, _, b = post('/api/voice', {'id': 'ru-dmitri'})
ok(st == 200 and wait_download('ru-dmitri'), 'the Piper voice Dmitri downloaded')
tts('Супертоник для английского.', 'en')
n_loaded = count(' loaded in ')
st7, v7, b7, t7 = tts('Читает голос Дмитрий.', 'ru')
ok(st7 == 200 and v7 == 'ru-dmitri' and count('tts program: ru-dmitri loaded') == 1 and 'tts program stopped (another voice)' in log()
   and len(programs()) == 1, 'another voice: the Supertonic program ends, another one starts (%s)' % v7)
st8, _, b8, _ = tts('Я пишу на Python.', 'ru')
ok(st8 == 200 and not re.search(r'tts ru-dmitri: \d+ pieces', log()),
   'a Piper voice reads the phrase as it is (no English pieces)')
ok(delete('/api/voice/ru-dmitri') == 200 and wait(lambda: not programs(), 10) and 'tts program stopped (a voice is deleted)' in log(),
   'deleting the voice in memory: the program ends first, the folder is deleted')
ok(not os.path.exists(os.path.join(ROOT, 'models', 'voices', 'vits-piper-ru_RU-dmitri-medium')), 'the folder of Dmitri is gone')

ok('came damaged' not in log() and 'a wrong answer' not in log() and 'other version' not in log(),
   'every answer of the program came whole: the hash of the speech matched (answers version 2)')

# ---------------------------------------------------------------- a broken program: sherpa-onnx-offline-tts reads
os.rename(PROG, PROG + '.good')
with open(PROG, 'w') as f: f.write('#!/bin/sh\nprintf "error\\tbroken on purpose\\n"\nexit 1\n')
os.chmod(PROG, 0o755)
post('/api/voice', {'id': 'supertonic-ru'})
st9, v9, b9, t9 = tts('Эту фразу читает sherpa-onnx-offline-tts.', 'ru')
ok(st9 == 200 and v9 == 'supertonic-ru' and seconds(b9) > 1, 'a broken program: the phrase is still read (%.2f s)' % t9)
ok('tts program did not start: broken on purpose' in log() and 'sherpa-onnx-offline-tts reads the phrase' in log(),
   'the log: the program did not start, sherpa-onnx-offline-tts read the phrase')
os.replace(PROG + '.good', PROG)
print('\n'.join(x for x in res if x.startswith('FAIL')) or '')
print('FAILS:', sum(1 for x in res if x.startswith('FAIL')), 'of', len(res))
