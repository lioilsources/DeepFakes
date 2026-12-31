# ROADMAP — DeepFakes

Pravdoměr: analýza teploty a tvrzení v článcích (Go API + SSE, Python ML workery, Flutter appka; LLM přes LiteLLM na SPARKu)

Rozdíl mezi plánem a skutečným stavem k **31. 12. 2026**, ověřeno proti hlavní větvi repa. Co z repa ověřit nejde, je označené „neověřeno“.

## Stav

- Stav: aktivní (M1 hotové, M2 rozpracováno)
- Poslední commit 2026-12-29
- Sdílené balíčky: žádost o hodnocení; chybí Ol1n Pass, telemetrie

## Zbývá

- [ ] M2 dokončit: lepší výběr pasáží (embedding + reranker místo lexikálního řazení), volba NLI enkodéru podle evalu, primární data (ČSÚ, Eurostat, PSP, GDELT, RSS Manipulátoři/Faktické.info), jazyk vysvětlení = jazyk uživatele, výsledky evalu do `docs/PRAVDOMER_EVAL.md` (`zdroj: docs/M2_CLAIMS.md`)
- [ ] iOS Share Extension: Dart strana je hotová, target se musí přidat v Xcode (`zdroj: app/README.md`, neověřeno, zda už přidán)
- [ ] App: obnovení výsledku po restartu a historie analýz, měření latence z appky, test na zařízení proti běžícímu API (`zdroj: app/README.md`)
- [ ] M3 srovnání dvou článků · M4 obrázky (provenance, detektory) · M5 video/audio · M6 registr zdrojů a veřejný leaderboard (blokuje právní konzultace, kdo a kdy je otevřené) · M7 store bez IAP (`zdroj: Prompts/00-PRAVDOMER_PLAN.md §9`)
- [ ] Po MVP: monetizace, konektory na API sociálních sítí, jazyky Tier 2 (`zdroj: plán §9`)

## Údržba

Po milníku odškrtni hotové, doplň nové a oprav datum. Podrobnosti patří do plánů, tady je jen výtah.
