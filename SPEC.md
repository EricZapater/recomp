# SPEC.md — Personal Body Recomposition & Fitness Tracker

## 1. Visió General i Objectiu
Aplicació web progressiva (PWA) autoallotjada i multi-usuari per centralitzar el seguiment de plans de recomposició corporal (pèrdua de greix i guany/manteniment de massa muscular) amb accés mòbil via HTTPS.

Funcionalitats principals:
1. Sistema multi-usuari (`master` + `N` usuaris gestionats) amb autenticació JWT persistent per a PWA mòbil i configuració individual editable.
2. Recordatoris intel·ligents via **Web Push (PWA)** (pesatge, entrenaments inclòs Cardio Z2, àpats, alerta de NEAT i fotos/cintura quinzenals).
3. Sincronització automàtica amb **Garmin Connect** (activitat diària, passos, son, cardio) i **Hevy** (entrenaments de força, sèries, càrregues, RIR) amb **fusió automàtica** de sessions solapades.
4. Registre nutricional ràpid per foto i/o descripció (extracció automàtica via Gemini multimodal), plantilles editables a base de dades (1 toc) i repetició d'àpats recents.
5. Seguiment corporal amb gràfics de tendència i revisió visual mitjançant sortida JSON estructurada (`schemas/body_progress_schema.json`), suportant comparatives de Dia 0, `<4` setmanes i `>=4` setmanes.
6. Xat assistent (*Coach*) amb *Tool Calling* (6 eines connectades a la BD real de l'usuari) i **Streaming SSE**.

---

## 2. Model Multi-Usuari, Perfil i Configuració

### 2.1 Rols i Bootstrap
- **Usuari `master`:** Té accés complet a la seva pròpia àrea de seguiment i al panell `/admin/users` per crear, activar/desactivar, restablir contrasenyes i gestionar els `N` usuaris del sistema.
- **Bootstrap inicial:** Si la taula `users` és buida, l'app habilita `/setup` (o crea el `master` a l'arrencada si s'han definit `ADMIN_EMAIL` i `ADMIN_PASSWORD` a `.env.backend`). Un cop creat el `master`, el registre públic queda tancat.
- **Autenticació mòbil:** Email + contrasenya que emeten un JWT d'accés curt i un *refresh token* llarg emmagatzemat a `refresh_tokens` perquè la PWA mòbil no tanqui sessió diàriament.
- **Aïllament:** Totes les taules de dades, claus R2, tokens de Garmin, xats i recordatoris estan aïllats estrictament per `user_id`.

### 2.2 Onboarding d'usuaris nous (Buit + Importació opcional)
- Quan el `master` crea un usuari nou, aquest comença **buit per defecte** (sense plantilles ni rutina imposades), amb una **opció explícita** (checkbox en crear-lo i botó a Configuració) per arrossegar/importar com a base editable:
  - El menú modular i les equivalències en pes cuit (`data/meal_templates.json` -> `meal_templates` i `carb_equivalents`).
  - La rutina setmanal (`data/workout_plan.json` -> `workout_plans`).

### 2.3 Font única de veritat (`user_settings`)
- Els objectius diaris, perfil físic, fites i preferències de recordatoris viuen a `user_settings` (editables des de la UI), eliminant valors fixats al codi o als prompts.
- Configuració de referència inicial per al seed base:
  - Calories: `2.100 kcal` (rang `2.050 – 2.150 kcal`) | Proteïna: `180 g` | Hidrats: `185 g` | Greixos: `70 g`
  - Activitat: `7.500` passos/dia mínim, `4` sessions de força/setmana, `timezone: Europe/Madrid`.
- Els prompts `prompts/coach_chat.txt` i `prompts/body_progress.txt` s'injecten dinàmicament amb el perfil, objectius i fites reals de l'usuari des de `user_settings`.

---

## 3. Arquitectura Tècnica, Infraestructura i CI/CD

### 3.1 Stack d'Aplicació
- **Backend (`recomp-backend`):** **Go 1.26** amb framework **Gin**, API REST JSON protegida per middleware JWT (`Authorization: Bearer <access_token>`). Executa automàticament les migracions SQL a l'arrencada i inclou `prompts/`, `schemas/` i `data/` dins la imatge Docker. Scheduler intern (cron) per a sincronitzacions i notificacions.
- **Worker Garmin (`recomp-garmin-worker`):** Microservei **Python** (`FastAPI` + `uvicorn` + `python-garminconnect` / `garth`) exposat només a la xarxa interna Docker (`:8001`), protegit per `GARMIN_WORKER_SECRET`. El backend Go és l'únic servei que accedeix a PostgreSQL i desxifra credencials; passa les credencials necessàries en cada petició i el worker desa els tokens OAuth/MFA per usuari al volum persistent `/data/garmin_tokens/{user_id}/` retornant JSON al backend.
- **Frontend (`recomp-frontend`):** **React 19 + TypeScript + Vite + Tailwind CSS** gestionat amb **pnpm**, dissenyat com a PWA *mobile-first* amb Service Worker per a instal·lació i Web Push.
- **Nginx *same-origin*:** Serveix la SPA i fa reverse proxy de `/api/*` cap a `http://recomp-backend:8080/api/*` sota el mateix domini (`recomp.ericzapater.cat`), eliminant CORS i amb `proxy_buffering off` per suportar **Streaming SSE** al xat.

### 3.2 Base de Dades i Desplegament Docker (Patró `yule`)
- **PostgreSQL 16:** Esquema definit a `db/001_init.sql`.
  - **Producció (`docker-compose.yml`):** Es connecta al PostgreSQL compartit del VPS a través de la xarxa externa `db` (`DB_HOST=postgres`, BD `recomp`) i s'exposa via **Traefik** a la xarxa externa `proxy` amb TLS Let's Encrypt (`certresolver=le`) al host `recomp.ericzapater.cat`.
  - **Desenvolupament (`docker-compose.dev.yml`):** Aixeca una instància local de `postgres:16-alpine` amb healthcheck i bind-mounts per iterar en local.

```text
                       Internet (HTTPS via Traefik + Let's Encrypt 'le')
                                           |
                                           v  xarxa externa: proxy
                        +------------------+------------------+
                        |  recomp-frontend (React + Nginx:80) |
                        |  Host: recomp.ericzapater.cat       |
                        |  - SPA + Service Worker (PWA/Push)  |
                        |  - Proxy /api/* (+ SSE) -> backend  |
                        +------------------+------------------+
                                           |  xarxa interna: recomp_net
                                           v
                        +------------------+------------------+
                        |  recomp-backend (Go 1.26 + Gin:8080)|
                        |  - Migracions SQL a l'arrencada     |
                        |  - JWT + AES-256-GCM + Web Push     |
                        |  - Cloudflare R2 privat (presigned) |
                        +--------+------------------+---------+
                                 |                  |
            xarxa interna:       | HTTP :8001       | xarxa externa: db
            recomp_net           v                  v
               +-----------------+------+   +-------+----------------+
               | recomp-garmin-worker   |-->| (Go accedeix a DB)     |
               | (Python + garminconn.) |   | PostgreSQL 16 compartit|
               | - Volum: garmin_tokens |   | (host: postgres)       |
               +------------------------+   +------------------------+
```

### 3.3 Emmagatzematge d'Imatges (Cloudflare R2 Privat — Patró `trainee`)
- **Preprocessament:** El backend Go redimensiona totes les imatges a màxim `1024px` pel costat llarg i les codifica en JPEG (qualitat 82%) abans d'enviar-les a Gemini o desar-les.
- **Cloudflare R2 privat:** Utilitza `aws-sdk-go-v2` apuntant a `https://<R2_ACCOUNT_ID>.r2.cloudflarestorage.com` amb claus privades (`users/{user_id}/meals/{uuid}.jpg` i `users/{user_id}/progress/{date}/{front|side}_{uuid}.jpg`).
- **Servit segur:** El frontend no accedeix mai a un bucket públic; el backend genera **URLs presignades GET temporals** (TTL 30 min) per mostrar fotos d'àpats i progrés corporal.
- **Fallback local:** Si les variables `R2_*` no estan configurades en desenvolupament, desa i serveix les imatges des de `./uploads` localment sota autenticació.

### 3.4 Models Google Gemini Configurables
- Els identificadors de model es configuren per variables d'entorn a `.env.backend` (mai fixats al codi):
  - `GEMINI_MEAL_MODEL` (anàlisi nutricional multimodal)
  - `GEMINI_PROGRESS_MODEL` (revisió visual corporal)
  - `GEMINI_COACH_MODEL` (xat amb *Tool Calling* i streaming SSE)

### 3.5 CI/CD (Patró `yule`)
- **`.github/workflows/ci.yml`:** Executa en PRs i push a `main` / `feat/*`: `go test` i `go build` (`backend`), `pnpm` typecheck + build (`frontend`), i lint/tests Python (`garmin-worker`).
- **`.github/workflows/deploy.yml`:** Compila i publica les 3 imatges a GHCR (`recomp-backend`, `recomp-frontend`, `recomp-garmin-worker`), copia `docker-compose.yml` a `/opt/apps/recomp` al VPS via SSH, executa `docker compose pull && docker compose up -d --remove-orphans`, i registra el desplegament a **RawCraft Monitor** (`https://api.monitor.ericzapater.cat/api/v1/deploys` amb `product_name: "recomp"`).

---

## 4. Especificació Funcional per Mòduls

### Mòdul 0: Autenticació, Usuaris i Configuració
- **Auth:** `POST /api/auth/setup` (només si `users` és buida), `POST /api/auth/login`, `POST /api/auth/refresh`, `POST /api/auth/logout`, `GET /api/auth/me`.
- **Administració (`role = 'master'`):** `GET/POST/PATCH/DELETE /api/admin/users` (crear usuaris amb opció d'importar plantilles/rutina base, activar/desactivar, resetejar contrasenya).
- **Configuració d'usuari:** `GET/PUT /api/settings` (perfil, objectius diaris, fites, zona horària, activació/pausa de recordatoris), `POST /api/settings/import-defaults` (importar/arrossegar plantilles d'àpats, equivalències i/o rutina base en qualsevol moment) i `GET/PUT /api/integrations` (desar `hevy_api_key` i credencials Garmin xifrades amb AES-256-GCM).

### Mòdul A: Integracions Externes, Fusió i Pla d'Entrenament
1. **Hevy Sync (`POST /api/sync/hevy` + Cron cada 2h):**
   - Consumeix `GET https://api.hevyapp.com/v1/workouts` paginat amb capçalera `api-key` de l'usuari.
   - Suporta **backfill inicial de 30 dies** (configurable) i sincronitzacions incrementals posteriors.
   - Calcula el volum total aixecat (`sum(reps * weight_kg)`) i desa el detall d'exercicis, sèries i RIR a `raw_payload`.
2. **Garmin Sync (`POST /api/sync/garmin` + Cron cada 4h):**
   - El backend Go crida `garmin-worker` passant l'usuari i credencials desxifrades; el worker sincronitza sempre els **últims 2–3 dies** (per consolidar passos nocturns i son d'ahir).
   - Extreu resum diari (`daily_activity`: passos, calories actives, minuts de son, pols en repòs) i activitats esportives (`workouts`).
   - **Gestió de MFA i salut:** Si Garmin requereix codi MFA, el worker retorna `mfa_pending` i es marca `garmin_mfa_pending = true` a `user_integrations`; la UI mostra l'estat de salut de les dues integracions (última sync, errors) i un modal per enviar el codi MFA (`POST /api/sync/garmin/mfa`).
3. **Fusió automàtica Hevy + Garmin per dia/hora:**
   - Quan arriba una sessió d'Hevy o de Garmin, el backend comprova si existeix una sessió de l'altra font per al mateix usuari amb inici dins `±30 minuts` o intervals solapats (especialment activitats `strength_training` de Garmin).
   - Si coincideixen, **es fusionen en un únic registre** a `workouts` (`source='merged'`): conserva `hevy_external_id`, `garmin_external_id`, exercicis/volum d'Hevy (`raw_payload`) i enriqueix `avg_hr`, `calories_burned` i `garmin_payload` sense duplicar la sessió.
4. **Pla d'Entrenament (`workout_plans`):**
   - CRUD `GET/PUT /api/workout-plan` per consultar la rutina del dia o de tota la setmana al gimnàs i editar exercicis/sèries/repeticions/RIR.

### Mòdul B: Nutrició, Plantilles a BD i Dashboard Diari
1. **Plantilles i Equivalències a BD (`meal_templates`, `carb_equivalents`):**
   - CRUD complet (`GET/POST/PUT/DELETE /api/meal-templates`, `GET/PUT /api/carb-equivalents`) per afegir, editar o desactivar opcions d'esmorzar, dinar modular, berenar, sopar i consultar equivalències en pes cuit des del mòbil.
2. **Anàlisi Nutricional per Foto i/o Descripció (`POST /api/meals/analyze`):**
   - Accepta `multipart/form-data` amb `image` (opcional si hi ha `description`), `description` (opcional si hi ha `image`), `meal_type` (suggerit automàticament segons franja horària i editable) i `eaten_at`.
   - Si hi ha imatge, la redimensiona a `1024px` JPEG 82%, la puja a R2 privat (`photo_key`) i crida `GEMINI_MEAL_MODEL` amb `prompts/meal_analyzer.txt` i `schemas/meal_analysis_schema.json`.
   - Retorna els 4 camps editables (`kcal`, `protein_g`, `carbs_g`, `fat_g`), el desglossament d'ingredients i la URL presignada per confirmar abans de desar via `POST /api/meals`.
3. **Registre ràpid i CRUD d'àpats:**
   - **1 toc des de plantilla:** `POST /api/meals` amb `template_id`.
   - **Repetir àpat recent:** Llista d'àpats recents únics dels **últims 15 dies** (`GET /api/meals/recent?days=15`) per clonar-ne un al moment.
   - **Navegació per dies i edició retroactiva:** Selector de data al Dashboard i llistat d'àpats, amb `PATCH /api/meals/:id` i `DELETE /api/meals/:id` (esborrant també l'objecte R2 associat si cal).
4. **Dashboard *mobile-first*:** Barres de progrés diari de calories, proteïna, hidrats, greixos i passos, resum de la rutina del dia i targeta d'**adherència setmanal** (sessions de força `X/N`, mitjana calòrica/proteïna i mitjana de passos).

### Mòdul C: Seguiment Corporal, Gràfics i Revisió Visual
1. **Registre diari (`POST/PUT /api/body-metrics`):** Upsert per `(user_id, recorded_at)` per poder registrar el pes al matí i afegir cintura o fotos més tard el mateix dia.
2. **Anàlisi Visual (`POST /api/body-metrics/analyze`):**
   - Puja `front_photo` i `side_photo` redimensionades (`1024px` JPEG 82%) a R2 privat (`users/{user_id}/progress/{date}/...`).
   - Selecciona els blocs d'imatges disponibles cronològicament:
     - **Dia 0 (1 bloc):** Només fotos actuals -> estimació inicial (*baseline*).
     - **Evolució curta (`<4` setmanes, 2 blocs):** Dia 0 + fotos actuals.
     - **Evolució completa (`>=4` setmanes, 3 blocs):** Dia 0 + registre més proper a fa 4 setmanes + fotos actuals.
   - Envia les imatges i un JSON dinàmic amb el perfil de l'usuari, mitjanes setmanals de pes/cintura i volum d'entrenament a `GEMINI_PROGRESS_MODEL` amb `prompts/body_progress.txt` i el JSON Schema `schemas/body_progress_schema.json`.
   - Desa automàticament `body_fat_est_pct`, `body_fat_range` i `ai_visual_analysis` (`report_markdown`) a `body_metrics` (editables manualment després).
3. **Visualització i Privacitat a la UI:**
   - Gràfics de tendència: corba de **pes diari + mitjana mòbil de 7 dies**, evolució de **cintura (cm)**, evolució de `%` greix estimat i progrés respecte a les fites (`milestones`).
   - Comparador visual *abans/després* amb **mode privacitat (fotos difuminades/*blur* fins que es toquen)** per poder obrir l'app en espais públics.

### Mòdul D: Xat Coach amb Tool Calling i Streaming SSE
- **Configuració:** Model `GEMINI_COACH_MODEL` amb `prompts/coach_chat.txt` (injectant `{{USER_CONTEXT}}` des de `user_settings`) i les 6 declaracions d'eines de `schemas/coach_tools.json`:
  - `get_today_summary()`
  - `get_weekly_progress(weeks)`
  - `get_recent_workouts(days)`
  - `get_meal_templates(meal_type)` (des de BD)
  - `get_workout_plan(day)` (des de BD)
  - `get_latest_body_analysis()` (Dia 0 + última anàlisi)
- **Sessions i Context (`chat_sessions`, `chat_messages`):**
  - Múltiples converses ("Nova conversa", llistat d'historial) enviant a Gemini una finestra màxima dels últims 20 missatges de la sessió.
  - Botons d'accés ràpid (*quick-action chips*: *"Què sopo avui?"*, *"Com va la setmana?"*, *"Què toca entrenar?"*).
- **Streaming SSE (`POST /api/chat/sessions/:id/messages`):**
  - Respon amb `Content-Type: text/event-stream` emetent esdeveniments: `tool_start` (per mostrar feedback tipus *"Consultant resum d'avui..."*), `tool_end`, `delta` (text progressiu en temps real), `done` i `error`.

### Mòdul E: Motor de Recordatoris i Web Push (PWA)
- **Infraestructura Web Push (Go pur, patró `trainee`):**
  - Implementació RFC 8291 (`aes128gcm`) + VAPID ES256. Si `VAPID_PUBLIC_KEY` / `VAPID_PRIVATE_KEY` són buits al `.env.backend`, es generen automàticament en arrencar i es desen a `system_settings`.
  - Endpoints: `GET /api/push/vapid-key`, `POST /api/push/subscribe`, `DELETE /api/push/subscribe`, `POST /api/push/test`.
  - Neteja automàtica de subscripcions expirades (`HTTP 404` / `410`) i taula `notification_logs` per evitar enviaments duplicats si el contenidor es reinicia.
- **Experiència PWA mòbil / iOS:**
  - Deep-linking des del Service Worker en clicar la notificació (`/meals/new`, `/body`, `/workouts`, `/plan`).
  - Guia integrada a Configuració per instal·lar la PWA a pantalla d'inici a iOS i botó explícit d'activació + prova de notificació.
  - Interruptor de **pausa / mode vacances** (`reminders_enabled`, `reminders_paused_until`) i personalització d'horaris a `user_settings.reminder_config`.
- **Planificació cron per defecte (avaluada segons la `timezone` de cada usuari):**
  - **08:00 (Dll, Dc, Dv, Dg):** Recordatori de pesatge en dejú si no hi ha registre avui -> `/body`.
  - **11:30 (Dll, Dt, Dc, Dj, Dv):** Recordatori de sessió d'entrenament del dia segons `workout_plans` (inclòs **Dimecres Cardio Z2**) -> `/plan`.
  - **15:30 / 21:30:** Recordatori suau si no s'ha registrat `lunch` o `dinner` -> `/meals/new`.
  - **19:30:** Alerta de NEAT si `steps < (steps_target * 0.7)` (ex. `< 5.500`) -> `/`.
  - **Dia 1 i 15 de cada mes (08:30):** Recordatori de fotos de control i perímetre abdominal -> `/body`.

---

## 5. Fases d'Implementació
1. **Fase 1 — Infra, Multi-usuari, Auth & R2:** `backend/`, `frontend/`, `garmin-worker/` skeletons, migracions SQL automàtiques (`db/001_init.sql`), bootstrap `master` + panell `/admin/users`, JWT (access + refresh), `user_settings` + importació opcional de dades base, client Cloudflare R2 privat (amb fallback local) i workflows CI/CD (`ci.yml`, `deploy.yml`). Verificació amb `docker compose -f docker-compose.dev.yml up --build`.
2. **Fase 2 — Nutrició Core, Plantilles a BD & Dashboard:** CRUD de `meal_templates` i `carb_equivalents`, CRUD complet d'àpats (manual, 1-toc des de plantilla, repetir àpat recent de 15 dies), navegació per dates i Dashboard *mobile-first* (barres kcal/macros/passos + adherència setmanal).
3. **Fase 3 — Integracions Hevy + Garmin, Fusió & Pla d'Entrenament:** `garmin-worker` complet (tokens persistents per usuari, sync 2-3 dies, flux MFA), sync Hevy paginat (backfill 30 dies), fusió automàtica Hevy+Garmin per dia/hora, monitor de salut de syncs, historial d'entrenaments i vista/edició de `workout_plans`.
4. **Fase 4 — IA Nutrició & Seguiment Corporal Visual:** Preprocessament `1024px` JPEG 82% + R2 privat, `POST /api/meals/analyze` (foto i/o descripció + `meal_type`), `body_metrics` upsert + `POST /api/body-metrics/analyze` (JSON estructurat 1/2/3 blocs), comparador visual amb *blur* i gràfics de tendència (pes + mitjana mòbil 7d, cintura, `%` greix, fites).
5. **Fase 5 — Xat Coach amb Tool Calling & Streaming SSE:** `chat_sessions`, finestra de context, prompt dinàmic `{{USER_CONTEXT}}`, les 6 eines connectades a BD, *quick-action chips* i streaming SSE end-to-end (Go -> Nginx -> React).
6. **Fase 6 — Web Push, Recordatoris & Poliment PWA:** Servei Web Push Go (VAPID auto-generat), `push_subscriptions` + `notification_logs`, crons multi-usuari per zona horària (inclòs dimecres Cardio Z2 i pausa/vacances), Service Worker amb deep-links, botó de test i guia d'instal·lació iOS.
