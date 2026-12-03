// Ttranslator: the reading-aloud program that keeps the voice in memory (1.5, the author's choice of 02.12.2026:
// "option A" — no wait for the voice to load at every phrase).
//
// The launcher (source/launcher/ttsserver.go) starts it with the options of a voice — the same options as
// sherpa-onnx-offline-tts takes — and keeps it while texts are read aloud. The voice is loaded once (about half a
// second); a phrase then takes only its synthesis. The program ends when its input closes: after 10 minutes without
// a phrase, from the menu «Память», when another voice is chosen or when the launcher exits.
//
// It calls the C API of the official sherpa-onnx library — the sherpa-onnx folder the launcher downloads with the
// first voice (libsherpa-onnx-c-api.so, sherpa-onnx-c-api.dll, libsherpa-onnx-c-api.dylib). The library is loaded
// while the program runs (--lib=PATH; without it — the library next to the program, as in the Android app), so the
// program is built with only the header c-api.h of sherpa-onnx (source/tts/c-api.h) and nothing else.
//
//   ttranslator-tts --lib=PATH --supertonic-duration-predictor=… --supertonic-text-encoder=…
//       --supertonic-vector-estimator=… --supertonic-vocoder=… --supertonic-tts-json=…
//       --supertonic-unicode-indexer=… --supertonic-voice-style=… [--num-threads=N]
//   ttranslator-tts --lib=PATH --vits-model=M --vits-tokens=T (--vits-data-dir=D | --vits-lexicon=L)
//       [--tts-rule-fsts=F] [--num-threads=N]
//
// After the voice is loaded it writes "ready\t<sample rate>\t<speakers>\t2\n" (2: the version of these answers) — or
// "error\t<message>\n" and ends with code 1. Then it reads phrases, one per line of its input (UTF-8; the text has no
// tabs and no line ends):
//
//   <id>\t<lang>\t<sid>\t<speed>\t<text>\n          lang: the language of a Supertonic voice ("-" for others)
//
// and answers each with a line, the speech — 16-bit mono PCM, little-endian — and a line with the FNV-1a hash (32 bits)
// of the speech's bytes, so that the launcher can tell speech that came damaged:
//
//   <id>\tok\t<samples>\t<sample rate>\n  <samples>×2 bytes  <id>\tend\t<hash, 8 hex digits>\n
//   <id>\terror\t<message>\n
//
// Its own messages and those of the library go to the error output; the answers have the output to themselves
// (the library's own output is moved to the error output). On Windows the output is binary: the C library writes a
// line end of a text output as \r\n — in the speech that is noise (1.5 test build, 03.12.2026: answers version 2).

#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
// after windows.h
#include <fcntl.h>
#include <io.h>
#include <shellapi.h>
#else
#include <dlfcn.h>
#include <unistd.h>
#endif
#ifdef __APPLE__
#include <mach-o/dyld.h>
#endif
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "c-api.h"

typedef const SherpaOnnxOfflineTts *(*CreateFn)(const SherpaOnnxOfflineTtsConfig *);
typedef void (*DestroyFn)(const SherpaOnnxOfflineTts *);
typedef int32_t (*CountFn)(const SherpaOnnxOfflineTts *);
typedef const SherpaOnnxGeneratedAudio *(*GenerateFn)(const SherpaOnnxOfflineTts *, const char *,
                                                      const SherpaOnnxGenerationConfig *,
                                                      SherpaOnnxGeneratedAudioProgressCallbackWithArg, void *);
typedef void (*FreeAudioFn)(const SherpaOnnxGeneratedAudio *);

static CreateFn create_tts;
static DestroyFn destroy_tts;
static CountFn sample_rate, num_speakers;
static GenerateFn generate;
static FreeAudioFn free_audio;
static FILE *answers; // the output for the answers only

#ifdef _WIN32
#define LIB_NAME "sherpa-onnx-c-api.dll"
#elif defined(__APPLE__)
#define LIB_NAME "libsherpa-onnx-c-api.dylib"
#else
#define LIB_NAME "libsherpa-onnx-c-api.so"
#endif

static const char *opt(const char *arg, const char *name) {
  size_t n = strlen(name);
  if (strncmp(arg, "--", 2) == 0 && strncmp(arg + 2, name, n) == 0 && arg[2 + n] == '=') return arg + 3 + n;
  return NULL;
}

// the library next to the program (the Android app keeps both in its folder of libraries)
static char *beside_program(void) {
  static char path[4096];
#ifdef _WIN32
  wchar_t wide[2048];
  DWORD n = GetModuleFileNameW(NULL, wide, 2048);
  if (n == 0 || n >= 2048 || !WideCharToMultiByte(CP_UTF8, 0, wide, -1, path, sizeof(path), NULL, NULL)) return NULL;
#elif defined(__APPLE__)
  uint32_t size = sizeof(path);
  if (_NSGetExecutablePath(path, &size) != 0) return NULL;
#else
  ssize_t n = readlink("/proc/self/exe", path, sizeof(path) - 1);
  if (n <= 0) return NULL;
  path[n] = 0;
#endif
  char *slash = strrchr(path, '/');
#ifdef _WIN32
  char *back = strrchr(path, '\\');
  if (!slash || (back && back > slash)) slash = back;
#endif
  if (!slash || (size_t)(slash + 1 - path) + strlen(LIB_NAME) + 1 > sizeof(path)) return NULL;
  strcpy(slash + 1, LIB_NAME);
  return path;
}

#ifdef _WIN32
// The path comes as UTF-8 (the launcher writes it so, on any system code page): the wide-character function
// opens it whatever letters the folder has; the libraries it needs (onnxruntime.dll) are looked for in its folder.
static HMODULE lib;
static int load_library(const char *path) {
  wchar_t wide[4096], full[4096];
  if (!MultiByteToWideChar(CP_UTF8, 0, path, -1, wide, 4096)) return 0;
  DWORD n = GetFullPathNameW(wide, 4096, full, NULL);
  if (n == 0 || n >= 4096) return 0;
  lib = LoadLibraryExW(full, NULL, LOAD_WITH_ALTERED_SEARCH_PATH);
  return lib != NULL;
}
static void *symbol(const char *name) { return (void *)GetProcAddress(lib, name); }
static const char *load_error(void) {
  static char msg[64];
  snprintf(msg, sizeof(msg), "Windows error %lu", (unsigned long)GetLastError());
  return msg;
}
#else
static void *lib;
static int load_library(const char *path) {
  lib = dlopen(path, RTLD_NOW | RTLD_LOCAL);
  return lib != NULL;
}
static void *symbol(const char *name) { return dlsym(lib, name); }
static const char *load_error(void) {
  const char *e = dlerror();
  return e ? e : "unknown error";
}
#endif

// one line of the input, without its line end; NULL at the end of the input
static char *read_line(void) {
  static char *buf = NULL;
  static size_t cap = 0;
  size_t len = 0;
  int c;
  while ((c = getchar()) != EOF && c != '\n') {
    if (len + 1 >= cap) {
      size_t ncap = cap ? cap * 2 : 4096;
      char *nb = (char *)realloc(buf, ncap);
      if (!nb) return NULL;
      buf = nb;
      cap = ncap;
    }
    buf[len++] = (char)c;
  }
  if (c == EOF && len == 0) return NULL;
  if (!buf) {
    buf = (char *)malloc(1);
    if (!buf) return NULL;
    cap = 1;
  }
  if (len && buf[len - 1] == '\r') len--;
  buf[len] = 0;
  return buf;
}

// the next field of a line split by tabs (the last field takes the rest of the line)
static char *field(char **rest, int last) {
  char *s = *rest;
  if (!s) return NULL;
  if (last) {
    *rest = NULL;
    return s;
  }
  char *tab = strchr(s, '\t');
  if (!tab) return NULL;
  *tab = 0;
  *rest = tab + 1;
  return s;
}

// a word for an answer line: tabs and line ends become spaces
static void clean(char *s) {
  for (; *s; s++)
    if (*s == '\t' || *s == '\n' || *s == '\r') *s = ' ';
}

static void answer_error(const char *id, const char *msg) {
  char m[512];
  snprintf(m, sizeof(m), "%s", msg);
  clean(m);
  fprintf(answers, "%s\terror\t%s\n", id, m);
  fflush(answers);
}

int main(int argc, char **argv) {
  const char *libpath = NULL, *model = NULL, *tokens = NULL, *data_dir = NULL, *lexicon = NULL, *rules = NULL;
  const char *st_dp = NULL, *st_te = NULL, *st_ve = NULL, *st_voc = NULL, *st_json = NULL, *st_idx = NULL,
             *st_style = NULL;
  int threads = 2;
#ifdef _WIN32
  // the arguments as UTF-8 (the launcher may pass a folder with any letters)
  int wargc = 0;
  wchar_t **wargv = CommandLineToArgvW(GetCommandLineW(), &wargc);
  if (wargv) {
    argc = wargc;
    argv = (char **)calloc((size_t)wargc + 1, sizeof(char *));
    for (int i = 0; argv && i < wargc; i++) {
      int n = WideCharToMultiByte(CP_UTF8, 0, wargv[i], -1, NULL, 0, NULL, NULL);
      argv[i] = (char *)malloc(n > 0 ? (size_t)n : 1);
      if (argv[i]) {
        argv[i][0] = 0;
        if (n > 0) WideCharToMultiByte(CP_UTF8, 0, wargv[i], -1, argv[i], n, NULL, NULL);
      }
    }
    if (!argv) return 2;
  }
  // the answers carry bytes of speech: no conversion of line ends. The copy of the output keeps the text mode of the
  // output — it is made binary itself ("wb" of _fdopen does not do it); the library's C runtime takes its output from
  // the standard handle — that goes to the error output too.
  _setmode(_fileno(stdin), _O_BINARY);
  int out = _dup(_fileno(stdout));
  if (out < 0) return 2;
  _setmode(out, _O_BINARY);
  _dup2(_fileno(stderr), _fileno(stdout));
  SetStdHandle(STD_OUTPUT_HANDLE, (HANDLE)_get_osfhandle(_fileno(stderr)));
  answers = _fdopen(out, "wb");
#else
  int out = dup(STDOUT_FILENO);
  dup2(STDERR_FILENO, STDOUT_FILENO);
  answers = fdopen(out, "w");
#endif
  if (!answers) return 2;

  for (int i = 1; i < argc; i++) {
    const char *a = argv[i], *v;
    if (!a) continue;
    if ((v = opt(a, "lib"))) libpath = v;
    else if ((v = opt(a, "vits-model"))) model = v;
    else if ((v = opt(a, "vits-tokens"))) tokens = v;
    else if ((v = opt(a, "vits-data-dir"))) data_dir = v;
    else if ((v = opt(a, "vits-lexicon"))) lexicon = v;
    else if ((v = opt(a, "tts-rule-fsts"))) rules = v;
    else if ((v = opt(a, "supertonic-duration-predictor"))) st_dp = v;
    else if ((v = opt(a, "supertonic-text-encoder"))) st_te = v;
    else if ((v = opt(a, "supertonic-vector-estimator"))) st_ve = v;
    else if ((v = opt(a, "supertonic-vocoder"))) st_voc = v;
    else if ((v = opt(a, "supertonic-tts-json"))) st_json = v;
    else if ((v = opt(a, "supertonic-unicode-indexer"))) st_idx = v;
    else if ((v = opt(a, "supertonic-voice-style"))) st_style = v;
    else if ((v = opt(a, "num-threads"))) threads = atoi(v);
    else {
      fprintf(answers, "error\tunknown option: %s\n", a);
      fflush(answers);
      return 2;
    }
  }
  int supertonic = st_dp || st_te || st_ve || st_voc || st_json || st_idx || st_style;
  if (supertonic ? !(st_dp && st_te && st_ve && st_voc && st_json && st_idx && st_style && !model)
                 : (!model || !tokens)) {
    fprintf(answers, "error\tno voice: the options of a Supertonic or a VITS (Piper) voice are needed\n");
    fflush(answers);
    return 2;
  }
  if (threads < 1) threads = 1;

  if (!libpath) libpath = beside_program();
  if (!libpath || !load_library(libpath)) {
    char m[600];
    snprintf(m, sizeof(m), "%s", load_error());
    clean(m);
    fprintf(answers, "error\tthe library of sherpa-onnx could not be loaded (%s): %s\n", libpath ? libpath : LIB_NAME, m);
    fflush(answers);
    return 1;
  }
  create_tts = (CreateFn)symbol("SherpaOnnxCreateOfflineTts");
  destroy_tts = (DestroyFn)symbol("SherpaOnnxDestroyOfflineTts");
  sample_rate = (CountFn)symbol("SherpaOnnxOfflineTtsSampleRate");
  num_speakers = (CountFn)symbol("SherpaOnnxOfflineTtsNumSpeakers");
  generate = (GenerateFn)symbol("SherpaOnnxOfflineTtsGenerateWithConfig");
  free_audio = (FreeAudioFn)symbol("SherpaOnnxDestroyOfflineTtsGeneratedAudio");
  if (!create_tts || !destroy_tts || !sample_rate || !num_speakers || !generate || !free_audio) {
    fprintf(answers, "error\tthe library of sherpa-onnx has no TTS functions\n");
    fflush(answers);
    return 1;
  }

  // zero fields get the defaults of the library (the same as those of sherpa-onnx-offline-tts)
  SherpaOnnxOfflineTtsConfig config;
  memset(&config, 0, sizeof(config));
  if (supertonic) {
    config.model.supertonic.duration_predictor = st_dp;
    config.model.supertonic.text_encoder = st_te;
    config.model.supertonic.vector_estimator = st_ve;
    config.model.supertonic.vocoder = st_voc;
    config.model.supertonic.tts_json = st_json;
    config.model.supertonic.unicode_indexer = st_idx;
    config.model.supertonic.voice_style = st_style;
  } else {
    config.model.vits.model = model;
    config.model.vits.tokens = tokens;
    config.model.vits.data_dir = data_dir ? data_dir : "";
    config.model.vits.lexicon = lexicon ? lexicon : "";
  }
  config.model.num_threads = threads;
  config.model.provider = "cpu";
  config.rule_fsts = rules ? rules : "";
  config.max_num_sentences = 1;

  const SherpaOnnxOfflineTts *tts = create_tts(&config);
  if (!tts) {
    fprintf(answers, "error\tthe voice could not be loaded: %s\n", supertonic ? st_te : model);
    fflush(answers);
    return 1;
  }
  fprintf(answers, "ready\t%d\t%d\t2\n", (int)sample_rate(tts), (int)num_speakers(tts));
  fflush(answers);

  int16_t *pcm = NULL;
  size_t pcm_cap = 0;
  char *line;
  while ((line = read_line()) != NULL) {
    if (!*line) continue;
    char *rest = line;
    char *id = field(&rest, 0), *lang = field(&rest, 0), *sid = field(&rest, 0), *speed = field(&rest, 0);
    char *text = field(&rest, 1);
    if (!id || !lang || !sid || !speed || !text) {
      answer_error(id ? id : "?", "a phrase needs five fields: id, lang, sid, speed, text");
      continue;
    }
    clean(id);
    // the language goes into a JSON string: two or three small Latin letters only
    int lang_ok = strlen(lang) >= 2 && strlen(lang) <= 3;
    for (const char *c = lang; lang_ok && *c; c++) lang_ok = *c >= 'a' && *c <= 'z';
    if (supertonic && !lang_ok) {
      answer_error(id, "a Supertonic phrase needs its language (two or three letters)");
      continue;
    }
    if (!*text) {
      answer_error(id, "no text");
      continue;
    }
    char extra[32] = "";
    SherpaOnnxGenerationConfig gen;
    memset(&gen, 0, sizeof(gen));
    gen.sid = atoi(sid);
    gen.speed = (float)atof(speed);
    if (gen.speed <= 0) gen.speed = 1.0f;
    if (supertonic) {
      snprintf(extra, sizeof(extra), "{\"lang\": \"%s\"}", lang);
      gen.extra = extra;
    }
    const SherpaOnnxGeneratedAudio *audio = generate(tts, text, &gen, NULL, NULL);
    if (!audio || audio->n <= 0) {
      if (audio) free_audio(audio);
      answer_error(id, "no speech was generated");
      continue;
    }
    size_t n = (size_t)audio->n;
    if (n > pcm_cap) {
      int16_t *np = (int16_t *)realloc(pcm, n * sizeof(int16_t));
      if (!np) {
        free_audio(audio);
        answer_error(id, "out of memory");
        continue;
      }
      pcm = np;
      pcm_cap = n;
    }
    for (size_t i = 0; i < n; i++) {
      float x = audio->samples[i] * 32767.0f;
      long r = (long)(x < 0 ? x - 0.5f : x + 0.5f);
      if (r > 32767) r = 32767;
      if (r < -32768) r = -32768;
      uint16_t u = (uint16_t)(int16_t)r;
      // little-endian whatever the processor
      ((unsigned char *)&pcm[i])[0] = (unsigned char)(u & 0xff);
      ((unsigned char *)&pcm[i])[1] = (unsigned char)(u >> 8);
    }
    uint32_t hash = 2166136261u; // FNV-1a over the bytes as they are written
    for (size_t i = 0; i < 2 * n; i++) {
      hash ^= ((const unsigned char *)pcm)[i];
      hash *= 16777619u;
    }
    fprintf(answers, "%s\tok\t%lu\t%d\n", id, (unsigned long)n, (int)audio->sample_rate);
    fwrite(pcm, sizeof(int16_t), n, answers);
    fprintf(answers, "%s\tend\t%08lx\n", id, (unsigned long)hash);
    fflush(answers);
    free_audio(audio);
  }
  destroy_tts(tts);
  return 0;
}
