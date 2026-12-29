# Pravdoměr API

Go služba: URL nebo vložený text → extrakce článku → teplota per odstavec (M1) a souběžně ověření tvrzení s citovanými zdroji (M2), obojí přes LLM na SPARKu → průběžné výsledky přes SSE. Postup ověřování: [`../docs/M2_CLAIMS.md`](../docs/M2_CLAIMS.md). Smlouva API je v [`../docs/API.md`](../docs/API.md).

## Struktura

| Balíček | Co dělá |
|---|---|
| `cmd/pravdomer-api` | konfigurace z env, start serveru |
| `internal/extract` | stažení stránky (bez přístupu do LAN, limit velikosti, UA DeepFakeBot), readability, dělení na odstavce, detekce jazyka |
| `internal/temperature` | bloky odstavců → paralelní LLM dotazy → validace citací → skóre podle `config/temperature.json` |
| `internal/claims` | extrakce tvrzení → hledání → stažení zdrojů → výběr pasáží → stance přes LLM → validace citací → verdikt podle `config/claims.json` |
| `internal/search` | Brave, Wikipedie, Google Fact Check; vrací jen URL, výsledky hledání se neukládají; denní limit dotazů |
| `internal/quote` | tvrdý gate: citace se drží, jen když je doslova v textu; offsety v UTF-16 pro appku |
| `internal/llm` | OpenAI-kompatibilní klient na LiteLLM gateway |
| `internal/service` | fronta jobů, cache podle URL/textu, SSE hub s replay, mazání textů po `CACHE_TTL` |
| `internal/httpapi` | HTTP + SSE, rate limit per zařízení |
| `internal/store` | Postgres (sqlc, migrace golang-migrate) a in-memory varianta pro testy a lokální běh |

`internal/temperature/prompt.md` je kopie `llm_prompts/temperature.md`, `internal/claims/{claims,stance}.md` kopie `llm_prompts/`; testy hlídají, že jsou stejné.

## Lokální běh

```sh
cd api
LLM_BASE_URL=http://SPARK_HOST:8080/v1 LLM_MODEL=openclaw-default go run ./cmd/pravdomer-api
```

Bez `DATABASE_URL` běží s pamětí (data se ztratí restartem). LLM na SPARKu jen přes broker: měření M1 spouští `bin/m1_smoke.sh` přes `sparkctl exec`.

## Proměnné

| Proměnná | Výchozí | |
|---|---|---|
| `LISTEN_ADDR` | `:8096` | |
| `DATABASE_URL` | – | `postgres://…`; migrace se aplikují při startu |
| `LLM_BASE_URL`, `LLM_API_KEY`, `LLM_MODEL` | `deepfake-llm` | alias v LiteLLM, cíl modelu je konfigurace |
| `SPARK_BROKER_URL`, `SPARK_BROKER_TOKEN` | prázdné = vypnuto | před analýzou si API řekne spark-brokeru o LLM (lease do nečinnosti, projekt `deepfake`) |
| `SPARK_SERVICES`, `SPARK_PRIORITY`, `SPARK_IDLE_MIN` | `qwen36`, `99`, `15` | služby, priorita (Olin 29. 12. 2026: „max prioritou a nečeká“), po kolika minutách bez analýz broker SPARK uvolní |
| `LLM_CONCURRENCY`, `LLM_BLOCK_CHARS` | 6, 1200 | paralelní dotazy na článek, velikost bloku |
| `WORKERS`, `QUEUE_SIZE` | 4, 200 | souběžné analýzy, fronta |
| `CACHE_TTL` | `168h` | potom se smaže text a citace, zůstanou metriky |
| `SUBMIT_EVERY`, `SUBMIT_BURST` | `20s`, 5 | rate limit per `X-Device-Id` |
| `TEMPERATURE_WEIGHTS` | vestavěný | cesta k vlastnímu JSON s váhami |
| `BOT_USER_AGENT` | DeepFakeBot | i pro Wikipedii a stahování zdrojů |
| `CLAIMS` | `on` | `off` vypne ověřování tvrzení |
| `CLAIMS_CONFIG` | vestavěný | cesta k vlastnímu `claims.json` (limity, váhy zdrojů, prahy verdiktu) |
| `BRAVE_API_KEY`, `BRAVE_DAILY_LIMIT` | –, 150 | Brave Search; prázdný klíč = vypnuto. 150/den (~12 dotazů na článek) přesahuje měsíční kredit zdarma, nad ním se platí |
| `BRAVE_STATE_FILE` | – | soubor s denním počtem dotazů, aby limit platil i po restartu; prázdný = jen v paměti. Compose ho ukládá do svazku `pravdomer-state`. Poškozený soubor zastaví start, nezapisovatelný vypne Brave |
| `GOOGLE_FACTCHECK_API_KEY` | – | Google Fact Check Tools; prázdný = vypnuto |
| `WIKIPEDIA` | `on` | hledání ve Wikipedii (bez klíče) |

## Gate

```sh
go vet ./... && go test -race ./...
sqlc generate   # po změně queries.sql nebo migrací; generovaný kód needitovat
```

Test proti Postgresu se spustí jen s `PRAVDOMER_TEST_DSN=postgres://…` (jednorázová DB).

## Nasazení

`docker-compose.yml` (Postgres + API, bez publikovaného portu, ven přes Cloudflare Tunnel). Hodnoty v `.env` podle `.env.example`. Nasazuje Olin.
