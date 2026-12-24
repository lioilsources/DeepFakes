# Release appky — TestFlight + Firebase App Tester + olin.now

Pipeline je z Distribution (`align-project.sh`, golden `Distribution/workflows/`): `ci.yml`, `release-ios.yml`, `release-android.yml`. Appka leží v `app/`, workflowy pracují s `working-directory: app`. Release spouští tag `v*` (`git tag v0.1.0 && git push origin v0.1.0`), verze se bere z tagu. Postup releasu: skill `release-flutter`.

| | |
|---|---|
| iOS bundle | `com.ol1n.pravdomer` |
| Share extension (zatím není) | `com.ol1n.pravdomer.ShareExtension` |
| App Group (pro share extension) | `group.com.ol1n.pravdomer` |
| Android | `com.ol1n.pravdomer` |
| API v release buildu | `https://pravdomer.ol1n.com` (výchozí `API_BASE` při `kReleaseMode`) |

## Odchylka od golden šablony

`ci.yml` má navíc job `api` (Go vet + test pro `api/`). Při dalším `align-project.sh` ho zkontroluj, skript ho přepíše.

`release-ios.yml` běží na runneru `xcode-27` (iOS 27 SDK kvůli ITMS-90725), golden má `macos-26`. `align-project.sh` runner vrací na `macos-26`, po něm ho vrať zpět.

## Jednou ručně (účty)

Postup a pasti: `Distribution/SKILL.md`. Pro Pravdoměr:

1. **Apple Developer → Identifiers:** App ID `com.ol1n.pravdomer`. App Group `group.com.ol1n.pravdomer` založ rovnou, bude potřeba pro share extension.
2. **Profiles** (Distribution → App Store): `Pravdomer AppStore` → `Distribution/Apple/Pravdomer/Pravdomer_AppStore.mobileprovision`. Až přibude share extension: druhý profil do `Distribution/Apple/Pravdomer/extensions/` a krok s `IOS_EXT_PROVISION_PROFILE_BASE64` podle vzoru `lioilsources/ThePill`.
3. **App Store Connect** → New App: iOS, bundle `com.ol1n.pravdomer`, SKU `ol1npravdomer`. Jméno v listingu je otevřené (Pravdoměr je pracovní název).
   - Privacy Policy URL: `https://lioilsources.github.io/DeepFakes/privacy.html`
   - Support URL: `https://lioilsources.github.io/DeepFakes/support.html`
   - Marketing URL: `https://olin.now/pravdomer`
4. **Firebase** → Android app `com.ol1n.pravdomer` → `google-services.json` do `Distribution/Android/Pravdomer/` (`Distribution/SKILL.md` krok 3).
5. **Secrets:** `cd Distribution && ./scripts/setup-gh-secrets.sh --repo lioilsources/DeepFakes --app Pravdomer` + ruční opravy z `Distribution/CLAUDE.md`. Bez `--app` by skript hledal složky `DeepFakes`.
6. **TestFlight:** v App Store Connect interní skupina testerů s přístupem ke všem buildům, jinak pozvánka nikomu nepřijde. `release-ios.yml` na to po uploadu jen upozorní.

## Server pro release buildy

Release build mluví jen s `https://pravdomer.ol1n.com`, HTTP povoluje jen debug/profile build. Bez nasazeného API testuj debug/profile build s `--dart-define=API_BASE=…`. Bez běžícího LLM API vrátí `llm_unavailable` a appka to ukáže.

## Žádost o hodnocení

Balíček `ol1n_liveops` (jen hodnocení, `app/lib/review/review.dart`). Checkpoint je dokončená analýza (`analysis_done`), chyba analýzy je negativní signál. Kdy se ukáže nativní dialog, rozhoduje balíček. V Nastavení je řádek „Ohodnotit appku“, který otevře stránku v obchodě.

Číselné App Store id je výchozí hodnota `kAppStoreId`; přepsat jde přes `--dart-define=APP_STORE_ID=…`. S prázdným id se řádek (a s ním ikona Nastavení) na iOS skryje. Stránka v App Storu se otevře až po vydání appky do obchodu.

## Nasazení API na NAS

- `~/deploy/DeepFakes` na NAS je klon repa, stack se spouští z `api/`: `docker compose up -d --build`. Hodnoty jsou v `api/.env` (vzor `.env.example`), ten se nikdy necommituje.
- Stack má vlastní tunel (`pravdomer-cloudflared`, `TUNNEL_TOKEN`). Veřejný hostname `pravdomer.ol1n.com` → `http://pravdomer-api:8096` se nastavuje u tunelu v Cloudflare Zero Trust.
- Výchozí adresní pooly Dockeru jsou na NAS vyčerpané, proto má stack vlastní malou síť (`PRAVDOMER_SUBNET`).
- Kontrola: `curl https://pravdomer.ol1n.com/healthz` vrátí `ok`.

## Privacy / support

GitHub Pages z `main /docs`: `index.html`, `privacy.html`, `support.html`. Markdown v `docs/` Pages ignorují (`.nojekyll`).
