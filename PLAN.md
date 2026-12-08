# Plan: Antigravity (Gemini) Orchestrator → kiro-cli Workers

Status: PLAN — Desain 2 DIPILIH Abdi 2026-12-08 (satu bridge, dua backend:
`delegate_agy` via ACP + `delegate_kiro` via subprocess, guardrail biaya di kode).
**Repo: BARU — `samdgea/agent-bridge`** (keputusan Abdi 2026-12-08; BUKAN branch
di agy-cli-wrapper, supaya wrapper v0.1.0 tetap bersih satu fungsi. Klien ACP
di-port sebagai package internal; **kerja LANGSUNG di `main`** — keputusan Abdi
2026-12-08, karena repo baru. Push ke origin tetap menunggu persetujuan per tahap).
**"GAS" diberikan Abdi 2026-12-08 19:26 WIB — implementasi dimulai.**
Repo GitHub dibuat + kode dibangun lokal dulu; push commit awal menunggu
persetujuan Abdi per tahap seperti yang disampaikan sebelum gas.
Lokasi target: **Mac lokal Abdi** (semua satu mesin, tanpa jaringan/VPS).

## Tujuan

Gemini di Antigravity jadi orchestrator (mikir, mecah tugas, milih model, review hasil).
Worker pool-nya CAMPURAN dua sumber:

- **Pool A — agy native**: Gemini Neon, Carbon, Hydrogen (bawaan Antigravity,
  orchestrator bisa delegasi langsung tanpa bridge).
- **Pool B — kiro-cli**: Claude, GPT, Grok, DeepSeek, MiniMax, GLM, Qwen3,
  Amazon Ergo, dst — sesuai akun Abdi. Pool ini yang dihubungkan lewat kiro-bridge.

Orchestrator berjalan di **Neon atau Carbon**. **Opus (agy) DILARANG dipakai**
— keputusan Abdi 2026-12-08: terlalu boros. Larangan ini ditulis eksplisit di
aturan routing orchestrator, bukan sekadar konvensi.

## Fakta terverifikasi (output terminal Abdi, 2026-12-08)

- `agy` 1.5.10 di `/Users/abdi/.local/bin/agy` (VPS punya 1.5.20 — beda versi, tidak masalah).
- `kiro-cli` 3.9.0 di `/Users/abdi/.local/bin/kiro-cli`.
- `kiro-cli chat` mendukung semua yang dibutuhkan bridge:
  - `--no-interactive` → mode headless.
  - `--model <MODEL>` → pilih model per panggilan.
  - `--list-models --format json` → daftar model aktif bisa dibaca programatik.
  - `--output-format stream-json` → event ACP sebagai JSON Lines di stdout
    (mengimplikasikan `--no-interactive`) → bridge bisa memisahkan event tool-call
    dari jawaban final secara terstruktur.
  - `--trust-tools <...>` / `--trust-all-tools` → kontrol izin tool tanpa prompt.
  - `--agent <AGENT>` → profil konteks Kiro (bisa pin model + prompt per profil).
  - `--effort <low|medium|high|xhigh|max>` → level usaha per tugas.
  - `--resume-id <SESSION_ID>` → kontinuitas sesi: delegasi lanjutan bisa
    melanjutkan sesi Kiro yang sama.
  - Engine: default headless = v2; v3 aktif bila `--trust-all-tools`.
    Bridge pakai v2 sebagai default (prediktabel), bisa di-override per panggilan.

## Arsitektur

```
┌──────────────────────────── Mac Abdi ────────────────────────────┐
│                                                                  │
│  Antigravity / agy                                               │
│  Gemini (Neon / Carbon — BUKAN Opus) = ORCHESTRATOR              │
│        │                                                         │
│        ├──► Pool A (native): worker agy Neon / Carbon / Hydrogen │
│        │                                                         │
│        │  MCP (stdio)                                            │
│        ▼                                                         │
│  kiro-bridge  (Go, stdlib-only — pola agy-cli-wrapper)           │
│        │  spawn proses                                           │
│        ▼                                                         │
│  kiro-cli chat --no-interactive --output-format stream-json      │
│             --model <pilihan Gemini> --trust-tools <set aman>    │
│        │                                                         │
│        ▼                                                         │
│  Pool B: Claude / GPT / Grok / DeepSeek / GLM / Qwen3 / …        │
└──────────────────────────────────────────────────────────────────┘
```

## Bagaimana "dua bridge" menyatu (pertanyaan Abdi, 2026-12-08)

Dua bridge TIDAK saling colok satu sama lain. Titik temunya adalah
**orchestrator (Gemini di Antigravity)** — dia yang manggil kedua pool.
agy-cli-wrapper kemarin pun perannya beda: dia membungkus agy untuk konsumen
OpenAI-compatible (9Router di VPS); di setup Mac lokal, Antigravity ngobrol
ke agy secara native sehingga wrapper itu tidak dipakai di jalur ini.

Ada dua desain penyambungan yang valid — **DIPILIH Abdi 2026-12-08: Desain 2**
(satu bridge, dua backend). Desain 1 di bawah ini dipertahankan sebagai catatan
alternatif yang ditolak.

### Desain 1 — Native + kiro-bridge (paling simpel)

- Pool A dikelola orchestrator Antigravity secara native (bawaan Agent
  Manager), tanpa bridge sama sekali.
- Pool B lewat kiro-bridge (MCP) — satu-satunya komponen baru.
- Plus: paling sedikit kode, worker Pool A tampil native di UI Antigravity.
- Minus: pilihan model Pool A sebatas yang Antigravity izinkan; guardrail
  biaya (larangan Opus/Sol) hanya berupa aturan teks untuk Gemini.

### Desain 2 — Satu bridge, dua backend (menyatu secara harfiah)

- Satu binary MCP server "agent-bridge" dengan dua backend di bawahnya:
  - `delegate_agy(model: neon|carbon|hydrogen, prompt, cwd)` → bicara ke
    `agy acp` lewat protokol ACP — **kode klien ACP dari agy-cli-wrapper
    dipakai ulang**.
  - `delegate_kiro(model: <model Kiro>, prompt, cwd)` → spawn kiro-cli
    headless seperti rancangan kiro-bridge.
- Gemini orchestrator memanggil SEMUA worker lewat satu pintu MCP.
- Plus: kontrol model eksplisit untuk kedua pool; guardrail biaya jadi KODE
  (bridge menolak model `opus` agy dan `gpt-5.6-sol` secara programatik,
  bukan sekadar aturan teks); logging delegasi terpusat.
- Minus: lebih banyak kode; worker Pool A tidak tampil sebagai agent native
  di UI Antigravity (mereka proses ACP di belakang tool).
- Catatan: agy di Mac versi 1.5.10, wrapper kemarin dites terhadap 1.5.20
  di VPS — perilaku ACP perlu diverifikasi ulang di Fase tes.

### Komponen

1. **kiro-bridge** — MCP server lokal (Go, stdlib-only, transport stdio).
   Tool yang diekspos ke Gemini:
   - `kiro_models()` → jalankan `kiro-cli chat --list-models --format json`
     (di-cache per sesi) supaya Gemini tahu model apa saja yang tersedia.
   - `kiro_delegate(prompt, model?, effort?, cwd, agent?, allow_shell?)` →
     spawn kiro-cli headless, parse stream-json, kembalikan: jawaban final,
     session_id baru, model yang dipakai, ringkasan tool-call yang dijalankan.
   - `kiro_continue(session_id, prompt, model?)` → `--resume-id`, untuk
     iterasi lanjutan pada konteks yang sama tanpa mengulang brief.
   - Mapping task→session_id disimpan bridge (file state kecil di
     `~/.local/share/kiro-bridge/`), jadi Gemini cukup pegang ringkasan,
     konteks penuh tetap di sisi Kiro (hemat token orchestrator).

2. **Registrasi MCP** di konfigurasi Antigravity/agy di Mac
   (verifikasi lokasi config saat implementasi: `mcp_config.json` Antigravity).

3. **Aturan routing orchestrator** — file rules untuk Gemini (GEMINI.md /
   Antigravity rules) berisi:
   - Kapan mengerjakan sendiri, kapan delegasi ke Pool A (agy native),
     kapan delegasi ke Pool B (kiro-bridge).
   - **Larangan keras: jangan pernah pakai Opus dari agy (boros).**
     Orchestrator sendiri jalan di Neon atau Carbon.
   - Tabel routing model (diisi dari hasil `--list-models` aktual):
     reasoning/arsitektur berat → Claude; alternatif/second opinion → GPT/Grok;
     tugas massal/murah → DeepSeek/Qwen/GLM/MiniMax; tugas yang cocok di
     ekosistem Gemini → Pool A (Neon/Carbon/Hydrogen); dst.
   - Kewajiban review hasil worker + cek `git diff` sebelum menyatakan selesai.

### Keamanan / izin worker

- Default trust set TERBATAS: `fs_read, fs_write, grep, glob, code`.
  Eksekusi shell hanya bila `allow_shell=true` dinyatakan eksplisit per delegasi.
- Worker selalu jalan di dalam repo git → semua perubahan bisa direview via diff
  dan di-revert. Tidak ada `--trust-all-tools` sebagai default.
- Timeout per delegasi (default 15 menit, bisa diatur) + kill proses anak.

## Fase implementasi

- **Fase 0** — SELESAI 2026-12-08: daftar model + tabel routing sudah terisi
  (lihat bagian "Daftar model Kiro terverifikasi").
- **Fase 1** — Tulis kiro-bridge (Go): 3 tool di atas + parser stream-json +
  state session. Test lokal dari terminal (panggil tool via MCP inspector /
  klien MCP sederhana).
- **Fase 2** — Registrasi ke Antigravity/agy + tes: prompt ke Gemini
  "delegasikan tugas X ke kiro model Y" → pastikan tool terpanggil dan hasil
  kembali utuh.
- **Fase 3** — Tulis aturan routing orchestrator, tes end-to-end di repo mainan:
  satu tugas dipecah Gemini jadi 2–3 delegasi beda model, hasil direview Gemini.
- **Fase 4 (opsional, di luar scope awal)** — profil `--agent` Kiro per peran
  (mis. agent "reviewer" pin Claude, agent "bulk" pin DeepSeek).

## Daftar model Kiro terverifikasi (Abdi, 2026-12-08)

Dari `kiro-cli chat --list-models --format json` — 23 model, default `auto`.
Kolom rate = rate_multiplier (Credit):

| Model ID | Konteks | Rate | Catatan |
|---|---|---|---|
| auto | 1M | 1.0 | default Kiro |
| amazon-ergo | 1M | 1.2 | experimental preview |
| claude-opus-5.5 | 1M | 2.0 | |
| claude-sonnet-5.5 | 1M | 1.3 | |
| claude-haiku-5.5 | 1M | 0.06 | sangat murah |
| gpt-5.6-sol | 986k | **4.4** | **termahal di seluruh daftar** |
| gpt-5.6-terra | 986k | 2.2 | |
| gpt-5.6-luna | 986k | 0.6 | |
| grok-4.7 | 500k | 2.7 | experimental preview |
| claude-opus-5 / 4.8 / 4.7 / 4.6 | 1M | 2.2 | legacy |
| claude-sonnet-5 / 4.6 | 1M | 1.3 | legacy |
| claude-opus-4.5 / sonnet-4.5 | 200k | 2.2 / 1.3 | legacy, konteks kecil |
| claude-haiku-4.5 | 200k | 0.4 | legacy — kalah murah dari haiku-5.5 |
| deepseek-3.2 | 164k | 0.25 | experimental preview |
| minimax-m2.5 | 196k | 0.25 | |
| minimax-m2.1 | 196k | 0.15 | experimental preview |
| glm-5 | 200k | 0.5 | |
| qwen3-coder-next | 256k | **0.05** | **termurah, khusus coder** |

### Tabel routing usulan (untuk aturan orchestrator)

- Reasoning/arsitektur berat → `claude-sonnet-5.5` (1.3); hanya tugas tersulit
  → `claude-opus-5.5` (2.0).
- Coding massal/boilerplate → `qwen3-coder-next` (0.05).
- Tugas cepat & ringan → `claude-haiku-5.5` (0.06).
- Bulk murah alternatif → `deepseek-3.2` / `minimax-m2.5` (0.25).
- Second opinion → `gpt-5.6-luna` (0.6) atau `gpt-5.6-terra` (2.2);
  `grok-4.7` (2.7) sesekali saja.
- Konteks raksasa / eksperimen → `amazon-ergo` (1.2).
- **Guardrail biaya: `gpt-5.6-sol` (4.4) hanya atas perintah eksplisit Abdi** —
  sejalan dengan larangan Opus di sisi agy.
- Model legacy seri 4.x TIDAK dipakai: harga sama/lebih mahal dari seri 5.5
  dengan konteks lebih kecil (satu-satunya pengecualian tidak ada — haiku-4.5
  pun kalah murah dari haiku-5.5).

## Yang belum terverifikasi

- ~~Daftar model persis di akun Kiro Abdi~~ — SELESAI 2026-12-08 (tabel di atas).
- Lokasi & format config MCP yang dibaca `agy` 1.5.10 di Mac (dicek Fase 2).
- Perilaku stream-json kiro-cli 3.9.0 secara persis (skema event) — dibaca dari
  output nyata pada Fase 1, bukan diasumsikan.
