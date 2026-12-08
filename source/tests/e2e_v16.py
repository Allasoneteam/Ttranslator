# 1.6 (the author's answers of 09.12.2026): dictation and a voice question longer than 30 seconds — up to 10 minutes,
# the text appears while the person speaks. The model is a stand-in (canned replies); Chromium's fake microphone plays
# a WAV file in a loop (3 s of «speech», 1 s of silence).
#   - in the page: the resampler of the recording gives the sound of resampleTo (chunk by chunk); the cutter closes a
#     piece in a pause after LISTEN.livePieceMin seconds, without a pause at the quietest place before LISTEN.maxSeconds;
#   - 🎤 (here with pieces of 3–6 s): the pieces go to the model one by one while the recording goes on, in order, each a
#     WAV of at most LISTEN.maxSeconds; the text of a piece appears in the field at once; under the field — the time of
#     the recording and how many pieces are recognized; a slow model (a held reply) — the queue grows; the second 🎤 —
#     the rest, then the rule of the author (the languages differ — a translation); «кусков: N, после конца записи …»;
#   - «Стоп» in the middle of the queue: the rest is dropped, the text recognized before stays, no translation; Esc
#     while recording: the same; the limit of the recording (LISTEN.maxDictation; here 5 s) ends it by itself;
#   - a voice question in «Спросить модель» longer than 30 s: its pieces appear in the question while the person
#     speaks; the second 🎤 — the whole text is one question.
# Usage: e2e_v16.py <work> <ui_url> <root>   (the launcher runs with TDOC_TEST_VISION)
import sys, json, os, io, re, time, base64, wave, struct, math, urllib.request
from playwright.sync_api import sync_playwright
W, URL, ROOT = sys.argv[1], sys.argv[2].rstrip('/'), sys.argv[3]
shots = os.path.join(W, 'shots', 'v16'); os.makedirs(shots, exist_ok=True)
fx = os.path.join(W, 'v16-fixtures'); os.makedirs(fx, exist_ok=True)
res = []
def ok(c, m): res.append(('OK  ' if c else 'FAIL') + ' ' + m); print(res[-1], flush=True)

# ---------------------------------------------------------------- fixtures
def write_wav(path, rate, x):
    with wave.open(path, 'wb') as w:
        w.setnchannels(1); w.setsampwidth(2); w.setframerate(rate)
        w.writeframes(b''.join(struct.pack('<h', int(max(-1, min(1, v)) * 32000)) for v in x))
def voice(rate, sec):
    # «speech»: two tones with a syllable rhythm (4 Hz), loud enough for the silence trimming of the page
    return [0.35 * (0.6 + 0.4 * math.sin(2 * math.pi * 4 * i / rate)) * (math.sin(2 * math.pi * 220 * i / rate) + 0.5 * math.sin(2 * math.pi * 660 * i / rate))
            for i in range(int(rate * sec))]
mic_wav = os.path.join(fx, 'mic.wav')      # the fake microphone (looped by Chromium): 3 s of speech, 1 s of silence
write_wav(mic_wav, 48000, voice(48000, 3) + [0.0] * 48000)

def wav_info(b64):
    b = base64.b64decode(b64)
    with wave.open(io.BytesIO(b)) as w:
        return w.getframerate(), w.getnchannels(), w.getnframes() / w.getframerate()

# ---------------------------------------------------------------- the stand-in model
calls, held = [], []
asr = {'parts': [], 'hold': 0}   # the texts of the pieces in order; hold — keep that many replies (a slow model)
ask_answer = {'text': 'Понятно. Это длинный вопрос.'}
def sse(text, prompt_ms=4200, predicted_ms=1300):
    words = text.split(' ')
    body = ''.join('data: ' + json.dumps({'choices': [{'delta': {'content': (w if i == 0 else ' ' + w)}}]}) + '\n\n' for i, w in enumerate(words))
    body += 'data: ' + json.dumps({'choices': [{'delta': {}, 'finish_reason': 'stop'}],
                                   'timings': {'prompt_n': 120, 'prompt_ms': prompt_ms, 'predicted_n': 12, 'predicted_ms': predicted_ms, 'predicted_per_second': 9.2}}) + '\n\ndata: [DONE]\n\n'
    return body
def is_audio(body):
    c = body['messages'][0]['content']
    return isinstance(c, list) and any(p.get('type') == 'input_audio' for p in c)
def answer_audio(route):
    text = asr['parts'].pop(0) if asr['parts'] else 'Лишний кусок.'
    route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse(text))
def reply(route):
    body = json.loads(route.request.post_data)
    calls.append(body)
    content = body['messages'][0]['content']
    if body['messages'][0].get('role') == 'system' and 'talking to you by voice' in content:
        route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse(ask_answer['text'], 900, 1100)); return
    if is_audio(body):
        if asr['hold'] > 0:
            asr['hold'] -= 1; held.append(route); return
        answer_audio(route); return
    src = content.split('\n\n')[-1] if isinstance(content, str) else ''
    route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse('EN[' + str(len(src)) + '] ' + src[:30]))
def release():
    while held: answer_audio(held.pop(0))
audio_calls = lambda: [c for c in calls if is_audio(c)]
text_calls = lambda: [c for c in calls if isinstance(c['messages'][0]['content'], str)]
secs = lambda cs: [wav_info(c['messages'][0]['content'][1]['input_audio']['data'])[2] for c in cs]

def wait(fn, timeout=30):
    # page.wait_for_timeout, not time.sleep: the canned replies (page.route) are answered only while Playwright runs
    t0 = time.time()
    while time.time() - t0 < timeout:
        try:
            if fn(): return True
        except Exception: pass
        page.wait_for_timeout(200)
    return False

with sync_playwright() as pw:
    b = pw.chromium.launch(args=['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream',
                                 '--use-file-for-fake-audio-capture=' + mic_wav, '--autoplay-policy=no-user-gesture-required'])
    ctx = b.new_context(viewport={'width': 1280, 'height': 900}, locale='ru-RU')
    ctx.add_init_script("try { sessionStorage.setItem('tdoc.window', '1'); sessionStorage.setItem('tdoc.welcome', 'done') } catch (e) {}")
    page = ctx.new_page(); errs = []
    page.on('pageerror', lambda e: errs.append(str(e)))
    page.route('**/v1/chat/completions', reply)
    page.goto(URL + '/'); page.wait_for_selector('body[data-model="ready"]', timeout=20000)

    # ================= in the page: the resampler of the recording and the cutter
    r = page.evaluate("""() => {
      const n = 48000 * 3, x = new Float32Array(n);
      let s = 12345; for (let i = 0; i < n; i++) { s = (s * 1103515245 + 12345) % 2147483648; x[i] = (s / 2147483648 - 0.5) * 0.8 + 0.3 * Math.sin(i / 7); }
      const ref = resampleTo(x, 48000, 16000);
      const rs = streamResampler(48000, 16000), parts = [];
      for (let i = 0; i < n; i += 4096) parts.push(rs.push(x.subarray(i, Math.min(n, i + 4096))));
      const out = new Float32Array(parts.reduce((a, p) => a + p.length, 0)); let o = 0; for (const p of parts) { out.set(p, o); o += p.length; }
      let d = 0; for (let i = 100; i < out.length - 100; i++) d = Math.max(d, Math.abs(out[i] - ref[i]));
      const same = streamResampler(16000, 16000).push(x.subarray(0, 1000));
      return { n: out.length, ref: ref.length, d, same: same.length === 1000 && same[5] === x[5] }; }""")
    ok(abs(r['n'] - r['ref']) <= 40 and r['d'] < 2e-3 and r['same'], 'the resampler of the recording (chunk by chunk) gives the sound of resampleTo: %d / %d samples, the largest difference %.1e' % (r['n'], r['ref'], r['d']))
    r = page.evaluate("""() => {
      const rate = 16000, sp = (sec) => Array.from({ length: Math.round(rate * sec) }, (_, i) => 0.3 * Math.sin(i / 3) * (0.6 + 0.4 * Math.sin(i / 600)));
      const sil = (sec) => new Array(Math.round(rate * sec)).fill(0);
      const run = (x) => { const out = []; const c = pieceCutter(rate, (p) => out.push(p.length / rate));
        for (let i = 0; i < x.length; i += 1365) c.push(Float32Array.from(x.slice(i, i + 1365)));
        out.push(c.flush().length / rate); return out; };
      let a = []; while (a.length < rate * 75) a = a.concat(sp(7), sil(1));
      const withPauses = run(a.slice(0, rate * 75));
      // where the cuts fall: in the pauses (8-second rhythm: speech 0–7, silence 7–8)
      let t = 0; const cutsIn = []; for (const p of withPauses.slice(0, -1)) { t += p; cutsIn.push(+(t % 8).toFixed(2)); }
      const noPause = run(sp(70));
      return { withPauses, cutsIn, noPause }; }""")
    wp = r['withPauses']
    ok(all(10 <= p <= 30 for p in wp[:-1]) and len(wp) >= 5 and all(7 <= c <= 8 for c in r['cutsIn']) and abs(sum(wp) - 75) < 0.1,
       'speech with pauses: pieces of 10–30 s cut in the pauses: %s; cuts at %s s of the 8-second rhythm' % (['%.1f' % p for p in wp], r['cutsIn']))
    ok(all(10 <= p <= 30 for p in r['noPause'][:-1]) and r['noPause'][-1] <= 30 and abs(sum(r['noPause']) - 70) < 0.1,
       'speech without pauses: pieces of 10–30 s, cut at the quietest place: %s' % ['%.1f' % p for p in r['noPause']])

    # ================= the file for pictures and speech (the first 🎤 asks and downloads it)
    mb = page.locator('#micBtn')
    mb.click()
    page.wait_for_selector('#mainView .dl-confirm')
    page.locator('#mainView .dl-confirm button.primary').click()
    ok(wait(lambda: 'Готово: нажмите 🎤 и говорите' in page.inner_text('#cleanNote'), 90), 'the file for speech: ' + page.inner_text('#cleanNote'))

    # ================= a long dictation (pieces of 3–6 s here): the text appears while the person speaks
    page.evaluate('LISTEN.livePieceMin = 3; LISTEN.maxSeconds = 6')
    calls.clear()
    asr['parts'] = ['Кусок один.', 'Кусок два.', 'Кусок три.', 'Кусок четыре.', 'Кусок пять.', 'Кусок шесть.']
    asr['hold'] = 1   # a slow model: the first piece waits — the queue grows
    mb.click()
    ok(wait(lambda: 'rec' in mb.get_attribute('class') and 'из 10:00' in page.inner_text('#cleanNote'), 10), 'recording, up to 10 minutes: ' + page.inner_text('#cleanNote'))
    ok(wait(lambda: 'распознано кусков: 0 из 2' in page.inner_text('#cleanNote'), 20), 'a slow model: two pieces wait, the recording goes on: ' + page.inner_text('#cleanNote'))
    ok(len(audio_calls()) == 1 and page.input_value('#src') == '', 'one piece at a time goes to the model')
    page.screenshot(path=os.path.join(shots, '1-dictation-queue.png'))
    release()
    ok(wait(lambda: page.input_value('#src').startswith('Кусок один. Кусок два.') and 'rec' in mb.get_attribute('class'), 20),
       'the text appears in the field while the recording goes on: %r' % page.input_value('#src'))
    page.wait_for_timeout(1500)
    note = page.inner_text('#cleanNote')
    ok(re.search(r'Запись \d:\d\d из 10:00 — говорите; ещё раз 🎤 — готово, Esc — отмена · распознано кусков: \d из \d', note) is not None, 'under the field: ' + note)
    page.screenshot(path=os.path.join(shots, '2-dictation-text.png'))
    mb.click()
    ok(wait(lambda: text_calls() and page.locator('#cards .card').count() > 0, 40), 'the second 🎤: the rest, then translated at once (the languages differ)')
    ac = audio_calls()
    got = page.input_value('#src')
    want = ' '.join(['Кусок один.', 'Кусок два.', 'Кусок три.', 'Кусок четыре.', 'Кусок пять.', 'Кусок шесть.'][:len(ac)])
    ok(len(ac) >= 3 and got == want, 'all pieces in order (%d): %r' % (len(ac), got))
    ss = secs(ac)
    ok(all(s <= 6.0 for s in ss) and all(s > 1.5 for s in ss[:-1]), 'each piece — a WAV of at most LISTEN.maxSeconds: %s' % ['%.1f' % s for s in ss])
    note = page.inner_text('#cleanNote')
    ok(re.search(r'^Речь \d+,\d с → текст за \d+,\d с · кусков: %d, после конца записи — \d+,\d с$' % len(ac), note) is not None, 'under the field: ' + note)
    ok(text_calls()[0]['messages'][-1]['content'].endswith(want), 'the whole text is translated')
    page.wait_for_selector('#goBtn:not([hidden])', timeout=30000)
    page.screenshot(path=os.path.join(shots, '3-dictation-done.png'))

    # ================= «Стоп» in the middle of the queue: the text recognized before stays, nothing else
    page.select_option('#srcSel', 'ru'); page.select_option('#tgtSel', 'en')
    page.fill('#src', '')
    calls.clear(); asr['parts'] = ['Первый.', 'Второй.', 'Третий.', 'Четвёртый.']
    mb.click()
    ok(wait(lambda: page.input_value('#src') == 'Первый.', 20), 'the first piece is in the field')
    asr['hold'] = 5
    page.wait_for_timeout(4500)
    mb.click()
    ok(wait(lambda: 'Распознаю конец записи: кусок 2 из' in page.inner_text('#cleanNote'), 10) and page.is_disabled('#micBtn'),
       'after the second 🎤: the rest of the queue, 🎤 waits: ' + page.inner_text('#cleanNote'))
    page.click('#stopBtn')
    ok(wait(lambda: page.inner_text('#cleanNote') == 'Диктовка остановлена — распознанный текст остался в поле.', 10) and page.is_visible('#goBtn')
       and not page.is_disabled('#micBtn'), '«Стоп»: ' + page.inner_text('#cleanNote'))
    asr['hold'] = 0; release()
    page.wait_for_timeout(1500)
    ok(page.input_value('#src') == 'Первый.' and not text_calls(), 'the rest is dropped, no translation: %r' % page.input_value('#src'))

    # ================= Esc while recording: the same
    page.fill('#src', '')
    calls.clear(); asr['parts'] = ['Раз.', 'Два.', 'Три.']
    mb.click()
    ok(wait(lambda: page.input_value('#src') == 'Раз.', 20), 'a piece is in the field')
    page.keyboard.press('Escape')
    ok(wait(lambda: 'rec' not in mb.get_attribute('class') and page.inner_text('#cleanNote') == 'Диктовка остановлена — распознанный текст остался в поле.', 5),
       'Esc: the recording stops: ' + page.inner_text('#cleanNote'))
    n = len(audio_calls())
    page.wait_for_timeout(2500)
    ok(len(audio_calls()) == n and page.input_value('#src') == 'Раз.' and not text_calls() and page.is_visible('#goBtn'), 'nothing more goes to the model, no translation')

    # ================= the limit of the recording (LISTEN.maxDictation; 5 s here) ends it by itself
    page.evaluate('LISTEN.maxDictation = 5')
    page.fill('#src', '')
    calls.clear(); asr['parts'] = ['До предела.', 'Конец.', 'Ещё.']
    mb.click()
    ok(wait(lambda: 'из 0:05' in page.inner_text('#cleanNote'), 10), 'the limit is shown: ' + page.inner_text('#cleanNote'))
    ok(wait(lambda: 'rec' not in mb.get_attribute('class') and text_calls(), 20) and page.input_value('#src').startswith('До предела.'),
       'at the limit the recording ends by itself and goes on as after the second 🎤: %r' % page.input_value('#src'))
    page.evaluate('LISTEN.maxDictation = 600')
    page.wait_for_selector('#goBtn:not([hidden])', timeout=30000)

    # ================= a voice question longer than 30 s: its pieces appear in the question while the person speaks
    page.click('#tabAsk')
    am = page.locator('#askMic')
    calls.clear(); asr['parts'] = ['Расскажи, пожалуйста,', 'о длинных реках', 'Европы и Азии.', 'Подробно.']
    ask_answer['text'] = 'Понятно. Это длинный вопрос.'
    am.click()
    ok(wait(lambda: page.locator('#askLog .msg.user.rec').count() == 1 and 'Запись 0:0' in page.inner_text('#askLog .msg.user.rec'), 10), 'a voice question: recording')
    ok(wait(lambda: 'Расскажи, пожалуйста,' in page.inner_text('#askLog .msg.user.rec .msg-body') and 'распознано кусков: 1 из' in page.inner_text('#askLog .msg.user.rec .msg-rec'), 20),
       'its first piece is in the question while recording: ' + page.inner_text('#askLog .msg.user.rec').replace('\n', ' | '))
    page.screenshot(path=os.path.join(shots, '4-ask-pieces.png'))
    page.wait_for_timeout(3500)
    am.click()
    ok(wait(lambda: page.locator('#askLog .msg.bot').count() == 1 and 'длинный вопрос' in page.inner_text('#askLog .msg.bot .msg-body'), 40), 'the answer')
    ask = [c for c in calls if c['messages'][0].get('role') == 'system' and 'talking to you by voice' in c['messages'][0]['content']]
    q = ask[0]['messages'][-1]['content'] if ask else ''
    n = len(audio_calls())
    want = ' '.join(['Расскажи, пожалуйста,', 'о длинных реках', 'Европы и Азии.', 'Подробно.'][:n])
    ok(len(ask) == 1 and n >= 2 and q == want, 'all pieces are one question (%d pieces): %r' % (n, q))
    um = page.inner_text('#askLog .msg.user')
    ok(um.startswith(want) and re.search(r'🎤 Речь \d+,\d с → текст за \d+,\d с', um) and page.locator('#askLog .msg.user .msg-rec').count() == 0,
       'the question stays in the chat: ' + um.replace('\n', ' | '))
    page.evaluate('LISTEN.livePieceMin = 10; LISTEN.maxSeconds = 30')
    ok(not errs, 'no page errors: %s' % errs[:3])
    b.close()

print('FAILS: %d of %d' % (sum(r.startswith('FAIL') for r in res), len(res)))
