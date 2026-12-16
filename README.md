# Personal Body Recomposition & Fitness Tracker (`recomp`)

Paquet d'especificacions, esquemes de base de dades, contractes IA i configuració d'infraestructura per desplegar l'aplicació PWA multi-usuari de seguiment de recomposició corporal a `https://recomp.ericzapater.cat`.

## Stack objectiu
- **Backend:** Go 1.26 (Gin, migracions SQL automàtiques, Web Push VAPID, Cloudflare R2 privat)
- **Garmin Worker:** Python (microservei HTTP intern amb `python-garminconnect`)
- **Frontend:** React 19 + TypeScript + Vite + Tailwind CSS (`pnpm`, PWA *mobile-first*, Nginx *same-origin* proxy)
- **Base de dades:** PostgreSQL 16 (compartit a producció via xarxa `db`, local en desenvolupament)
- **Desplegament:** Docker Compose + Traefik + GHCR + RawCraft Monitor

## Estructura del paquet

- `SPEC.md`: Especificació funcional, d'arquitectura multi-usuari, R2, Web Push, SSE i pla en 6 fases.
- `AGENT_PROMPT.md`: Instrucció inicial neta per als agents d'implementació.
- `docker-compose.yml`: Orquestració de producció (imatges GHCR, Traefik a `recomp.ericzapater.cat`, xarxes externes `proxy` i `db`).
- `docker-compose.dev.yml`: Orquestració local de desenvolupament (inclou `postgres:16-alpine` i bind-mounts).
- `.env.example`, `.env.backend.example`, `.env.garmin.example`: Plantilles de variables d'entorn per a Compose, Backend Go i Garmin Worker.
- `db/001_init.sql`: Esquema inicial multi-usuari de PostgreSQL 16 (16 taules).
- `prompts/`: System prompts aïllats en text pla per a cada mòdul d'IA:
  - `meal_analyzer.txt`
  - `body_progress.txt`
  - `coach_chat.txt`
- `schemas/`: Contractes JSON estrictes per a Structured Outputs i Function Calling (compatibles amb Gemini API):
  - `meal_analysis_schema.json`
  - `body_progress_schema.json`
  - `coach_tools.json`
- `data/`: Dades mestres opcionals per importar als usuaris nous:
  - `meal_templates.json`: Menú modular i equivalències en pes cuit.
  - `workout_plan.json`: Rutina de força + Cardio Z2 (5 dies).
