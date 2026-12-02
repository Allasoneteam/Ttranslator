# djvu-rs in Ttranslator

djvu-rs (Lev Matyushkin, MIT licence) opens DjVu files inside the window: the text layer of pages that have one, and
the pages as pictures — for the thumbnails and for the model to read scans (the author's consent: 02.12.2026). It is
written in Rust and compiled to WebAssembly; no DjVuLibre, no GPL. The page loads it only when a DjVu file is opened
(`import('/djvu/djvu_rs.js')`); nothing is fetched from the network.

Source: the npm package `djvu-rs` 0.46.0 (published by its author, 17.11.2026; repository
github.com/matyushkin/djvu-rs): `https://registry.npmjs.org/djvu-rs/-/djvu-rs-0.46.0.tgz`, 491 186 bytes, SHA-256
`faf96ec6749760912a09e6b05a106d5e5ab8c71203b229189eb783c5412b5a66` (the registry's SHA-512 matches).

| File here | From the package | SHA-256 |
|---|---|---|
| `djvu_rs.js` | `djvu_rs.js` — picks the build: SIMD where the engine has it, otherwise the plain one | `f6f06f420cb48461c501e090a741702d3c1be1a8e2bba4719b713fc02196e0da` |
| `scalar/djvu_rs.js` | `scalar/djvu_rs.js` (the same file as `simd128/djvu_rs.js`) | `d11b7e6352b933736f4d1431eb1cee4bffbb399ed7adcf18385d1c8e3cd48ac0` |
| `scalar/djvu_rs_bg.wasm` | `scalar/djvu_rs_bg.wasm` | `9a0b16e66316e36814f1af855c868087f8f66acf0a2d9f664f7d3462eeb00aaf` |
| `simd128/djvu_rs.js` | `simd128/djvu_rs.js` | `d11b7e6352b933736f4d1431eb1cee4bffbb399ed7adcf18385d1c8e3cd48ac0` |
| `simd128/djvu_rs_bg.wasm` | `simd128/djvu_rs_bg.wasm` | `ae8a5cfda1a8a79a119bb1993424a3c691254ce57a83b33dff291608cd801cea` |
| `LICENSE` | `LICENSE` — MIT | `9b634d974fb7ccacccc877fa6b36016eb48884b09732485d7ad92b6294699163` |
| `THIRD_PARTY_NOTICES` | `THIRD_PARTY_NOTICES` — the 36 Rust crates inside the WebAssembly files (MIT, one under the Unicode licence v3) and their licence texts | `f7ff28d1b1e97a7fee43ac939305d9f18c8a45f0a5ba5c68c671b41d5d9e9506` |

Not taken: the TypeScript declarations (`*.d.ts`) and the package's READMEs.

What the page uses: `WasmDocument.from_bytes` (the whole file), `page_count`, `page(i)`: `text()` (the text layer;
paragraphs — by its separators, or by the gaps between lines from `text_zones_json`), `dpi`, `width_at`, `height_at`
and `render(dpi)` (RGBA pixels). A DjVu split into several files (an "indirect" document) cannot be opened from one
file — the page says so.

To update: take the same files of a newer `djvu-rs`, write the new version and hashes here, in `THIRD-PARTY.txt`
(`source/release.sh`, `source/release-macos.sh`, `android/THIRD-PARTY.txt`) and in «О программе», and run the tests
(`e2e_files.py` opens the DjVu files of `source/tests/fixtures`).
