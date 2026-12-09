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
#     speaks; the second 🎤 — the whole text is one question;
#   - the conversation without the button (another fake microphone: 0.8 s of silence, 2 s of «speech», 2.2 s of
#     silence): the detector of speech in the page (start, end after LISTEN.autoPause); the button next to 🎤 turns it
#     on — «Слушаю…», the question ends with the pause, the answer, then «Слушаю…» again, twice; while the model
#     answers the microphone waits («рация»); Esc turns it off; with talkEcho 'quiet' (the conversation test) the
#     microphone listens during the answer and speech stops the answer; silence for LISTEN.autoIdle turns it off;
#     🎤 turns it off and records as before;
#   - the translator for two (the author's choice of 09.12.2026: a window of its own, the button «Для двоих» in the
#     header; «Говорит A» / «Говорит B»): two halves, each in its language (the labels of B — in B's language); A speaks —
#     the text in A's half, the translation (the same request as the work window) in B's half, with 🔊 and «Копировать»;
#     B answers (B's button ends A's turn if A forgot) — recognized in English, translated into Russian; «Копировать»,
#     «Сохранить .txt»; Esc cancels a recording; «Обновить» erases; the phone: B's half on top, upside down.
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
talk_wav = os.path.join(fx, 'talk.wav')    # the conversation without the button: a question every 5 s, pauses of 2.2 s
write_wav(talk_wav, 48000, [0.0] * int(48000 * 0.8) + voice(48000, 2) + [0.0] * int(48000 * 2.2))

def wav_info(b64):
    b = base64.b64decode(b64)
    with wave.open(io.BytesIO(b)) as w:
        return w.getframerate(), w.getnchannels(), w.getnframes() / w.getframerate()

# ---------------------------------------------------------------- the stand-in model
calls, held = [], []
asr = {'parts': [], 'hold': 0}   # the texts of the pieces in order; hold — keep that many replies (a slow model)
ask_answer = {'text': 'Понятно. Это длинный вопрос.', 'hold': 0}
held_ask = []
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
        if ask_answer['hold'] > 0:
            ask_answer['hold'] -= 1; held_ask.append(route); return
        route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse(ask_answer['text'], 900, 1100)); return
    if is_audio(body):
        if asr['hold'] > 0:
            asr['hold'] -= 1; held.append(route); return
        answer_audio(route); return
    src = content.split('\n\n')[-1] if isinstance(content, str) else ''
    route.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse('EN[' + str(len(src)) + '] ' + src[:30]))
def release():
    while held: answer_audio(held.pop(0))
def release_ask():
    while held_ask:
        r = held_ask.pop(0)
        try: r.fulfill(status=200, headers={'Content-Type': 'text/event-stream'}, body=sse(ask_answer['text'], 900, 1100))
        except Exception: pass   # the page gave up the request (the answer was interrupted)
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

    # ================= the conversation without the button (another fake microphone: a question every 5 s)
    b = pw.chromium.launch(args=['--use-fake-ui-for-media-stream', '--use-fake-device-for-media-stream',
                                 '--use-file-for-fake-audio-capture=' + talk_wav, '--autoplay-policy=no-user-gesture-required'])
    ctx = b.new_context(viewport={'width': 1280, 'height': 900}, locale='ru-RU')
    ctx.add_init_script("try { sessionStorage.setItem('tdoc.window', '1'); sessionStorage.setItem('tdoc.welcome', 'done') } catch (e) {}")
    page = ctx.new_page(); errs = []
    page.on('pageerror', lambda e: errs.append(str(e)))
    page.route('**/v1/chat/completions', reply)
    page.goto(URL + '/'); page.wait_for_selector('body[data-model="ready"]', timeout=20000)
    r = page.evaluate("""() => {
      const rate = 16000, sp = (sec) => Array.from({ length: Math.round(rate * sec) }, (_, i) => 0.3 * Math.sin(i / 3));
      const sil = (sec) => new Array(Math.round(rate * sec)).fill(0), noise = (sec) => Array.from({ length: Math.round(rate * sec) }, () => (Math.random() - 0.5) * 0.002);
      const run = (x) => { const d = speechDetector(rate), ev = []; let t = 0;
        for (let i = 0; i < x.length; i += 1365) { const e = d.push(Float32Array.from(x.slice(i, i + 1365))); t += Math.min(1365, x.length - i) / rate; if (e) ev.push([e, +t.toFixed(2)]); }
        return { ev, startAt: d.startAt }; };
      return { clean: run(sil(1).concat(sp(1.2), sil(0.6), sp(1), sil(2))), noisy: run(noise(1).concat(sp(1), noise(2))), click: run(sil(1).concat(sp(0.1), sil(2))) }; }""")
    c, n = r['clean'], r['noisy']
    ok([e for e, _ in c['ev']] == ['start', 'end'] and 1.0 <= c['startAt'] <= 1.05 and 1.2 <= c['ev'][0][1] <= 1.4 and 5.25 <= c['ev'][1][1] <= 5.45,
       'the detector of speech: start after 0.2 s of speech, a pause of 0.6 s does not end it, the end after 1.5 s of silence: %s, from %.2f s' % (c['ev'], c['startAt']))
    ok([e for e, _ in n['ev']] == ['start', 'end'] and not r['click']['ev'], 'over a quiet noise the same; a click of 0.1 s is not speech: %s / %s' % (n['ev'], r['click']['ev']))
    au = page.locator('#askAuto')
    ok(au.is_visible() and au.get_attribute('title').startswith('Разговор без кнопки: модель слушает сама') and au.locator('svg').count() == 1
       and page.evaluate("document.querySelector('#askAuto').previousElementSibling.id") == 'askMic', 'the button of the conversation without the button stands next to 🎤')
    calls.clear(); asr['parts'] = ['Сколько времени?', 'А какой сегодня день?', 'Спасибо.', 'Ещё вопрос.']
    ask_answer['text'] = 'Не знаю точно.'
    au.click()
    ok(wait(lambda: 'on' in au.get_attribute('class').split() and page.locator('#askLog .msg.user.listening').count() == 1
            and 'Слушаю…' in page.inner_text('#askLog .msg.user.listening'), 10)
       and 'пока программа говорит, микрофон молчит' in page.inner_text('#askVoiceNote'), 'on: «Слушаю…»; without the conversation test — «рация»: ' + page.inner_text('#askVoiceNote'))
    ok(wait(lambda: 'speaking' in au.get_attribute('class').split() and page.locator('#askLog .msg.user.listening').count() == 0, 10)
       and 'пауза — вопрос готов' in page.inner_text('#askLog .msg.user.rec'), 'speech begins: the question is recorded: ' + page.inner_text('#askLog .msg.user.rec').replace('\n', ' | '))
    page.screenshot(path=os.path.join(shots, '5-auto-recording.png'))
    ok(wait(lambda: page.locator('#askLog .msg.bot').count() == 1 and 'Не знаю точно.' in page.inner_text('#askLog .msg.bot'), 20)
       and page.inner_text('#askLog .msg.user >> nth=0').startswith('Сколько времени?'), 'the pause ends the question: the answer comes')
    ok(wait(lambda: page.locator('#askLog .msg.bot').count() == 2 and page.inner_text('#askLog .msg.user >> nth=1').startswith('А какой сегодня день?'), 20),
       'then «Слушаю…» again — the second question and its answer by themselves')
    # while the model answers, the microphone waits («рация»)
    ask_answer['hold'] = 1
    ok(wait(lambda: held_ask, 20), 'the third question goes to the model (its answer is held)')
    page.wait_for_timeout(2500)
    ok(page.locator('#askLog .msg.user.rec').count() == 0 and not page.evaluate('!!mic'), 'while the model answers, nothing is recorded')
    release_ask()
    ok(wait(lambda: page.locator('#askLog .msg.user.listening').count() == 1 or page.locator('#askLog .msg.user.rec').count() == 1, 10), 'after the answer — «Слушаю…» again')
    page.screenshot(path=os.path.join(shots, '6-auto-listening.png'))
    page.keyboard.press('Escape')
    ok(wait(lambda: 'on' not in au.get_attribute('class').split() and page.locator('#askLog .msg.user.rec').count() == 0 and not page.evaluate('!!mic'), 5),
       'Esc turns it off: no recording, the button is off')
    nb = page.locator('#askLog .msg.bot').count()
    page.wait_for_timeout(5500)
    ok(page.locator('#askLog .msg.bot').count() == nb and page.locator('#askLog .msg.user.rec').count() == 0, 'and nothing more is heard')
    # with the conversation test «the program does not hear itself»: the microphone listens during the answer, and
    # speech stops the answer
    page.evaluate("store.set('talkEcho', { verdict: 'quiet', time: Date.now() })")
    page.click('#askReset')
    calls.clear(); asr['parts'] = ['Расскажи длинную историю.', 'Хватит, другой вопрос.', 'Ещё.', 'Ещё.']
    ask_answer['hold'] = 1
    au.click()
    ok(wait(lambda: 'перебить ответ голосом' in page.inner_text('#askVoiceNote'), 5), 'with «quiet» the note says one may interrupt: ' + page.inner_text('#askVoiceNote'))
    ok(wait(lambda: held_ask, 20), 'the question goes to the model (its answer is held)')
    ok(wait(lambda: page.locator('#askLog .msg.user.listening, #askLog .msg.user.rec').count() == 1 and page.evaluate('!!askCtl'), 10),
       'the microphone listens while the model answers')
    ok(wait(lambda: page.evaluate('!askCtl && !!mic && !!mic.vad && mic.vad.started') and 'speaking' in au.get_attribute('class').split(), 15)
       and page.locator('#askLog .msg.bot').count() == 0, 'speech stops the answer (the answer that had not begun is gone)')
    release_ask()
    ok(wait(lambda: any('Хватит, другой вопрос.' in x for x in page.locator('#askLog .msg.user').all_inner_texts()), 20), 'and the new question is heard: %s'
       % [x.split('\n')[0] for x in page.locator('#askLog .msg.user').all_inner_texts()])
    page.click('#askAuto')
    ok(wait(lambda: 'on' not in au.get_attribute('class').split() and not page.evaluate('!!mic'), 5), 'the button again — off')
    page.evaluate("localStorage.removeItem('tdoc.talkEcho')")
    release_ask(); page.wait_for_timeout(500)
    # silence for LISTEN.autoIdle (2 s here; nothing is loud enough to be speech) turns it off
    page.evaluate('LISTEN.autoStartDb = 200; LISTEN.autoIdle = 2')
    au.click()
    ok(wait(lambda: 'on' not in au.get_attribute('class').split(), 10) and page.inner_text('#askVoiceNote') == 'Разговор без кнопки выключен: 2 секунд тишины.'
       and page.locator('#askLog .msg.user.rec').count() == 0, 'silence turns it off: ' + page.inner_text('#askVoiceNote'))
    page.evaluate('LISTEN.autoStartDb = 12; LISTEN.autoIdle = 30')
    # 🎤 turns it off and records as before
    au.click()
    ok(wait(lambda: page.locator('#askLog .msg.user.listening').count() == 1, 10), 'on again')
    page.click('#askMic')
    ok(wait(lambda: 'on' not in au.get_attribute('class').split() and 'rec' in page.get_attribute('#askMic', 'class') and 'ещё раз 🎤 — готово' in page.inner_text('#askLog .msg.user.rec'), 10),
       '🎤: off, and an ordinary voice question is recorded')
    page.keyboard.press('Escape')
    ok(wait(lambda: not page.evaluate('!!mic'), 5), 'Esc: the recording is cancelled')

    # ================= the translator for two
    page.evaluate("store.set('duoLangs', { a: 'ru', b: 'en' })")
    ok(page.is_visible('#duoBtn') and page.inner_text('#duoBtn').strip() == 'Для двоих' and page.locator('#duoBtn svg').count() == 1, 'the header button «Для двоих»')
    page.click('#duoBtn')
    sides = page.evaluate("""[...document.querySelectorAll('.duo-side')].map(s => ({ who: s.dataset.who, lang: s.querySelector('select').value,
      btn: s.querySelector('.duo-mic').innerText.trim(), empty: (s.querySelector('.duo-empty') || {}).innerText || '' }))""")
    ok(page.is_visible('#duoView') and [(x['who'], x['lang'], x['btn']) for x in sides] == [('a', 'ru', 'Говорить'), ('b', 'en', 'Speak')]
       and sides[1]['empty'].startswith('Press “Speak”'), 'the window: half A in Russian, half B in English (its labels too): %s' % sides)
    ok(page.evaluate("getComputedStyle(document.querySelector('.duo')).gridTemplateColumns").count('px') == 2, 'a computer: two columns')
    tts_req = []
    page.on('request', lambda r: tts_req.append(r.url) if r.url.endswith('/api/tts') else None)
    calls.clear(); asr['parts'] = ['Добрый день! Как пройти к вокзалу?', 'Go straight ahead, then turn left.']
    ma, mbb = page.locator('.duo-side[data-who="a"] .duo-mic'), page.locator('.duo-side[data-who="b"] .duo-mic')
    ma.click()
    ok(wait(lambda: 'rec' in ma.get_attribute('class') and 'Запись 0:0' in page.inner_text('.duo-side[data-who="a"] .duo-msg.own'), 10), 'A speaks: the turn is recorded in A’s half')
    page.wait_for_timeout(2600)
    ma.click()
    ok(wait(lambda: page.locator('.duo-side[data-who="b"] .duo-msg.other .duo-text').inner_text().startswith('EN['), 30), 'the translation appears in B’s half')
    ac, tc = audio_calls(), text_calls()
    ok(len(ac) == 1 and 'in Russian into Russian text.' in ac[0]['messages'][0]['content'][0]['text'], 'recognized in Russian')
    ok(len(tc) == 1 and 'into English' in tc[0]['messages'][-1]['content'] and tc[0]['messages'][-1]['content'].endswith('Добрый день! Как пройти к вокзалу?'),
       'translated into English with the request of the work window')
    ok(page.inner_text('.duo-side[data-who="a"] .duo-msg.own .duo-text') == 'Добрый день! Как пройти к вокзалу?'
       and page.locator('.duo-side[data-who="b"] .duo-msg.other .duo-meta button.speak').count() == 1, 'A’s half: the own text; B’s half: the translation with 🔊')
    ok(not tts_req, 'no English voice here — nothing is read aloud (the half says so): ' + page.inner_text('.duo-side[data-who="b"] .duo-voice'))
    page.screenshot(path=os.path.join(shots, '7-duo.png'))
    # B answers; B's button also ends A's turn when A forgot to press
    calls.clear(); asr['parts'] = ['Спасибо!', 'Go straight ahead, then turn left.']
    ma.click()
    page.wait_for_timeout(2500)
    mbb.click()
    ok(wait(lambda: 'rec' in mbb.get_attribute('class') and 'rec' not in ma.get_attribute('class'), 10), 'B’s button: A’s turn is done, B speaks')
    page.wait_for_timeout(2600)
    mbb.click()
    ok(wait(lambda: page.locator('.duo-side[data-who="a"] .duo-msg').count() == 3 and page.locator('.duo-side[data-who="a"] .duo-msg.other .duo-text').nth(0).inner_text().startswith('EN['), 30),
       'two more turns: three messages in each half')
    ac, tc = audio_calls(), text_calls()
    ok(['in Russian into' in c['messages'][0]['content'][0]['text'] for c in ac] == [True, False] and 'in English into English text.' in ac[1]['messages'][0]['content'][0]['text'],
       'A’s turn in Russian, B’s in English')
    ok([('into English' in c['messages'][-1]['content'], 'into Russian' in c['messages'][-1]['content']) for c in tc] == [(True, False), (False, True)], 'translated in order: into English, into Russian')
    own_a = page.locator('.duo-side[data-who="a"] .duo-msg .duo-text').all_inner_texts()
    own_b = page.locator('.duo-side[data-who="b"] .duo-msg .duo-text').all_inner_texts()
    ok(own_a[:2] == ['Добрый день! Как пройти к вокзалу?', 'Спасибо!'] and own_a[2].startswith('EN[') and own_b[2] == 'Go straight ahead, then turn left.'
       and own_b[0].startswith('EN[') and own_b[1].startswith('EN['),
       'each half is the conversation in its language: %s / %s' % (own_a, own_b))
    page.evaluate("() => { window.__copied = null; navigator.clipboard.writeText = async (x) => { window.__copied = x; }; }")
    page.click('#duoCopyBtn')
    cp = page.evaluate('window.__copied') or ''
    ok(cp.startswith('Переводчик для двоих — ') and 'Русский: Добрый день! Как пройти к вокзалу?' in cp and '→ Английский: EN[' in cp and 'Английский: Go straight ahead, then turn left.' in cp,
       '«Копировать»: the whole conversation: %r' % cp[:160])
    page.evaluate('() => { window.showSaveFilePicker = undefined; }')
    with page.expect_download() as dl:
        page.click('#duoSaveBtn')
    data = open(dl.value.path(), 'rb').read().decode('utf-8-sig')
    ok(dl.value.suggested_filename.startswith('Разговор для двоих ') and dl.value.suggested_filename.endswith('.txt') and '\r\nРусский: Спасибо!\r\n' in data,
       '«Сохранить .txt»: %s' % dl.value.suggested_filename)
    # Esc while recording: the turn is gone; «Обновить» erases
    ma.click()
    ok(wait(lambda: 'rec' in ma.get_attribute('class'), 10), 'A speaks again')
    page.keyboard.press('Escape')
    ok(wait(lambda: 'rec' not in ma.get_attribute('class') and page.locator('.duo-side[data-who="a"] .duo-msg').count() == 3, 5), 'Esc: the recording is cancelled, its turn is gone')
    # the phone: B's half on top, upside down
    page.set_viewport_size({'width': 412, 'height': 915})
    page.wait_for_timeout(300)
    geo = page.evaluate("""() => { const a = document.querySelector('.duo-side[data-who="a"]').getBoundingClientRect(), b = document.querySelector('.duo-side[data-who="b"]').getBoundingClientRect();
      return { bTop: b.top < a.top, rot: getComputedStyle(document.querySelector('.duo-side[data-who="b"]')).transform, sw: document.documentElement.scrollWidth, w: innerWidth }; }""")
    ok(geo['bTop'] and geo['rot'].startswith('matrix(-1') and geo['sw'] <= geo['w'], 'a phone: B’s half on top, upside down, nothing wider than the screen: %s' % geo)
    page.screenshot(path=os.path.join(shots, '8-duo-phone.png'))
    page.set_viewport_size({'width': 1280, 'height': 900})
    page.click('#duoClearBtn')
    ok(page.locator('.duo-msg').count() == 0 and page.locator('.duo-empty').count() == 2, '«Обновить»: the conversation is erased')
    page.click('#closeDuoBtn')
    ok(page.is_hidden('#duoView'), '«Назад» closes the window')
    ok(not errs, 'no page errors: %s' % errs[:3])
    b.close()

print('FAILS: %d of %d' % (sum(r.startswith('FAIL') for r in res), len(res)))
