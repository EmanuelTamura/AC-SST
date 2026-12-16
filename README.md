# AC-SST — Sistema para la investigación y el análisis causal de accidentes laborales

AC-SST registra accidentes de trabajo, conduce su investigación con tres metodologías causales independientes
(Causalidad de Pérdidas, Árbol de Causas y Cinco Porqués), apoya al investigador con un asistente de IA supervisado,
gestiona el plan de acciones correctivas y preventivas y genera el informe final en PDF.

> **Estado:** versión funcional para evaluación y piloto. **No se declara lista para producción**: revise
> la sección [Pendientes y limitaciones](#pendientes-y-limitaciones) antes de desplegarla con datos reales.

## Contenido

1. [Arquitectura](#arquitectura)
2. [Requisitos](#requisitos)
3. [Instalación y ejecución local](#instalación-y-ejecución-local)
4. [Ejecución con Docker Compose](#ejecución-con-docker-compose)
5. [Variables de entorno](#variables-de-entorno)
6. [Usuarios, roles y permisos](#usuarios-roles-y-permisos)
7. [Caso demostrativo](#caso-demostrativo)
8. [Asistente de IA](#asistente-de-ia)
9. [Integración con iDempiere](#integración-con-idempiere)
10. [API, Swagger y Postman](#api-swagger-y-postman)
11. [Pruebas](#pruebas)
12. [Despliegue y copias de seguridad](#despliegue-y-copias-de-seguridad)
13. [Cambios respecto de la plantilla](#cambios-respecto-de-la-plantilla)
14. [Funcionalidades completadas](#funcionalidades-completadas)
15. [Pendientes y limitaciones](#pendientes-y-limitaciones)

## Arquitectura

**Monolito modular**: un único binario Go sirve la API REST/JSON y los tres frontends compilados. Cada dominio es un
módulo con su propio paquete (handlers, validación y SQL), comunicados por llamadas internas, sin microservicios.

```
AC-SST/
├── backend/                     Go 1.26 · módulo "acsst"
│   ├── cmd/acsst/               punto de entrada (config → migraciones → seed → servidor HTTP)
│   ├── migrations/              SQL versionado, aplicado automáticamente al iniciar
│   ├── api/                     openapi.yaml (servido en /api/openapi.yaml y /api/docs)
│   ├── internal/platform/       config, database (pgx + transacciones), httpx, storage (archivos)
│   ├── internal/modules/
│   │   ├── auth                 sesiones, contraseñas, roles/permisos, acceso por investigación
│   │   ├── users, organizations, catalogs, audit
│   │   ├── accidents, investigations, evidence
│   │   ├── causal               3 metodologías + validación metodológica
│   │   ├── ai                   asistente (proveedor Anthropic o modo demostrativo)
│   │   ├── actions              plan de acción, seguimiento y eficacia
│   │   ├── reports              informe final PDF versionado
│   │   ├── stats                indicadores calculados en PostgreSQL
│   │   └── idempiere            adaptador REST + adaptador de pruebas (mock)
│   ├── internal/seed/           usuario administrador, usuarios y caso demostrativos
│   └── tests/                   pruebas de integración (build tag "integration")
├── apps/admin/                  Aplicación web (React 18 + Vite) → /admin/
├── apps/pwa/                    PWA de campo (React + Vite, instalable) → /app/
├── apps/portal/                 Portal de acceso (Astro) → /
├── docs/postman/                colección y entorno de Postman
├── Dockerfile                   compilación multietapa (frontends + Go) → imagen mínima
└── docker-compose.yml           aplicación + PostgreSQL 16
```

| Ruta servida | Contenido |
|---|---|
| `/` | Portal Astro |
| `/admin/` | Aplicación web: tablero, accidentes, investigaciones, acciones, administración |
| `/app/` | PWA de campo: registro rápido y captura de evidencias desde el móvil |
| `/api/...` | API REST |
| `/api/docs` | Swagger UI · `/api/openapi.yaml` especificación |
| `/api/health` | Estado del servicio y de la base de datos |

Decisiones relevantes:

- **Archivos fuera de la base de datos.** Evidencias e informes se guardan en `STORAGE_DIR` con nombre aleatorio y
  huella SHA-256; la base guarda solo los metadatos.
- **Transacciones** en las operaciones compuestas (registrar accidente + abrir investigación, nodos + vínculos,
  generación de informe, importaciones).
- **Permisos en el backend.** Cada endpoint exige un permiso; además, supervisores y auditores solo ven las
  investigaciones a las que se les concedió acceso. Los datos personales del trabajador se enmascaran en el servidor.
- **Auditoría** de inicios de sesión, cambios, descargas de evidencias, uso de IA e intercambios con iDempiere.

## Requisitos

- Go **1.26** o superior
- Node.js **20** o superior (solo para compilar los frontends)
- PostgreSQL **14+** (probado con 16)
- Opcional: Docker y Docker Compose

## Instalación y ejecución local

```bash
cp .env.example .env            # complete DB_PASSWORD y, si lo desea, ADMIN_PASSWORD / DEMO_USERS_PASSWORD
npm run db:up                   # PostgreSQL en Docker (o use una instancia propia)
npm run install:all             # dependencias de los tres frontends
npm run build:frontends         # compila y copia a ./public
npm start                       # backend en http://localhost:3000 (aplica migraciones y seed)
```

El backend lee `.env` desde el directorio actual o el superior. Si `ADMIN_PASSWORD` o `DEMO_USERS_PASSWORD` están
vacíos se generan contraseñas aleatorias que se muestran **una sola vez** en el log de arranque; en el primer
ingreso el sistema obliga a cambiarlas.

Desarrollo con recarga en caliente (con el backend en marcha):

```bash
npm run dev:web      # http://localhost:5174/admin/  (proxy /api → :3000)
npm run dev:pwa      # http://localhost:5175/app/
npm run dev:portal   # http://localhost:4321/
```

Binario compilado: `npm run build:all` produce `public/` y `bin/acsst`.

## Ejecución con Docker Compose

```bash
cp .env.example .env            # defina al menos DB_PASSWORD
docker compose up -d --build
docker compose logs app         # contraseñas generadas en el primer arranque
```

La imagen se construye en varias etapas (Node para los frontends, Go para el binario) y se ejecuta como usuario no
privilegiado. Volúmenes: `pgdata` (base de datos) y `uploads` (evidencias e informes). Puertos publicados
configurables con `APP_PORT_HOST` y `DB_PORT_HOST`.

## Variables de entorno

Todas están documentadas en [`.env.example`](.env.example). Las principales:

| Variable | Uso |
|---|---|
| `APP_ENV` | `development` o `production` (en producción: cookies `Secure`; el arranque se rechaza con `SEED_DEMO_USERS=true` o con `ADMIN_PASSWORD` de menos de 12 caracteres) |
| `APP_BASE_URL` | URL pública, usada en los enlaces de recuperación de contraseña |
| `DATABASE_URL` o `DB_*` | Conexión a PostgreSQL |
| `STORAGE_DIR`, `MAX_UPLOAD_MB` | Almacenamiento de archivos |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | Administrador inicial |
| `SEED_DEMO`, `SEED_DEMO_USERS`, `DEMO_USERS_PASSWORD` | Caso y usuarios demostrativos |
| `ANTHROPIC_API_KEY`, `AI_MODEL`, `AI_EFFORT` | Asistente de IA (sin clave: modo demostrativo) |
| `IDEMPIERE_*` | Integración ERP |
| `CORS_ORIGINS` | Solo para desarrollo con los servidores de Vite |

**Nunca** suba `.env` al repositorio (está en `.gitignore`). Las claves de IA e iDempiere solo se leen en el backend y
no se exponen en la API ni en los registros (la bitácora de iDempiere redacta credenciales y tokens).

## Usuarios, roles y permisos

| Rol | Puede |
|---|---|
| **Administrador** (`admin`) | Todo, incluida la gestión de usuarios y organizaciones, auditoría, integración y eliminación de accidentes |
| **Investigador SST** (`investigator`) | Registrar accidentes y trabajadores, investigar, analizar, usar la IA, gestionar acciones, generar informes, conceder acceso |
| **Supervisor** (`supervisor`) | Consultar las investigaciones asignadas, registrar seguimiento y verificar eficacia de acciones |
| **Consultor / Auditor** (`auditor`) | Solo lectura de las investigaciones asignadas, informes e indicadores |

Usuarios de demostración (solo con `SEED_DEMO_USERS=true`, nunca en producción):

| Correo | Rol |
|---|---|
| `admin@acsst.local` (configurable con `ADMIN_EMAIL`) | Administrador |
| `investigador@acsst.local` | Investigador SST |
| `supervisor@acsst.local` | Supervisor |
| `auditor@acsst.local` | Consultor / Auditor |

Las contraseñas provienen de `.env` o se generan aleatoriamente; no hay contraseñas fijas en el código.

Seguridad implementada: contraseñas con bcrypt (coste 12, mínimo 10 caracteres con letras y números), sesiones
opacas con hash SHA-256 y expiración, cookie HttpOnly + `SameSite=Strict` y cabecera anti-CSRF `X-ACSST-Client`,
bloqueo tras 5 intentos fallidos, límite de solicitudes por IP en autenticación, recuperación de contraseña con token
de un solo uso (60 min), cabeceras de seguridad HTTP y registro de auditoría.

## Caso demostrativo

Con `SEED_DEMO=true` se crea una empresa ficticia con seis accidentes; uno de ellos con la investigación completa
(evidencias, tres análisis, hipótesis, causas, acciones con seguimiento). Todo registro demostrativo lleva
`is_demo = true`, el código `DEMO-` y se muestra con la franja **«CASO DEMOSTRATIVO — DATOS FICTICIOS»**.
Los datos demostrativos están separados por el selector de conjunto de datos (`dataset=real|demo`): los listados,
indicadores e informes nunca los mezclan con los registros reales.

## Asistente de IA

- Se ejecuta **solo en el backend**; la clave se toma de `ANTHROPIC_API_KEY`.
- Tareas: mejorar la descripción, revisar evidencias, proponer causas posibles, proponer medidas y revisar la coherencia.
- Reglas impuestas en el prompt y verificadas en el servidor: no inventar evidencias (solo se aceptan IDs existentes),
  distinguir hechos / inferencias / hipótesis, citar el sustento, advertir información insuficiente, no culpar al
  trabajador y no reemplazar al investigador.
- Cada sugerencia queda **Pendiente** hasta que una persona la acepta, modifica, rechaza o confirma; puede registrarse
  como hipótesis pendiente de verificación.
- **Sin clave** el sistema entra en **modo demostrativo**: reglas deterministas sobre los datos del caso, identificadas
  en la interfaz, la API y el informe como «no generadas por IA».

## Integración con iDempiere

Módulo `internal/modules/idempiere`, con tres modos (`IDEMPIERE_MODE`):

| Modo | Comportamiento |
|---|---|
| `disabled` | La integración responde 503 |
| `mock` | **Adaptador de pruebas**: datos ficticios, identificados como tales; las organizaciones importadas se marcan como demostrativas y solo se exportan acciones demostrativas |
| `rest` | Cliente para la API REST de iDempiere (plugin REST de la comunidad, `/api/v1`) |

Operaciones: probar conexión, importar organizaciones (`AD_Org`) como empresas, importar empleados
(`C_BPartner` con `IsEmployee`) e exportar acciones como solicitudes (`R_Request`) con control de duplicados. Todo
intercambio se registra en una bitácora con credenciales redactadas.

> ⚠️ **La integración REST no se ha probado contra una instancia real de iDempiere.** Los endpoints usados
> (`POST /api/v1/auth/tokens`, `GET /api/v1/models/{tabla}?$filter=...`, `POST /api/v1/models/{tabla}`) corresponden
> al plugin REST de iDempiere, pero los nombres de tabla y columnas, el tipo de solicitud y los permisos dependen de
> cada instalación (por eso las tablas son configurables). Antes de usarla:
> 1. Instale y habilite el plugin REST en iDempiere y cree un usuario/rol con acceso a esas tablas.
> 2. Configure `IDEMPIERE_BASE_URL`, credenciales, `IDEMPIERE_CLIENT_ID`, `IDEMPIERE_ROLE_ID`, `IDEMPIERE_ORG_ID`
>    e `IDEMPIERE_REQUEST_TYPE_ID`.
> 3. Use «Probar conexión» en *Administración → Integración* y revise la bitácora antes de importar o exportar.

## API, Swagger y Postman

- Especificación OpenAPI 3: [`backend/api/openapi.yaml`](backend/api/openapi.yaml) — Swagger UI en `/api/docs`.
- Postman: [`docs/postman/AC-SST.postman_collection.json`](docs/postman/AC-SST.postman_collection.json) y el entorno
  [`AC-SST.local.postman_environment.json`](docs/postman/AC-SST.local.postman_environment.json).
  Complete las contraseñas en el entorno y ejecute las carpetas en orden: autenticación, CRUD de accidentes,
  investigación, evidencias, acciones, sincronización con iDempiere (adaptador de pruebas) y limpieza. Cada solicitud
  incluye pruebas del código esperado, tanto de éxito como de error (401, 403, 404, 409, 422).
  Las escrituras usan el conjunto demostrativo para no alterar registros reales.

  Con Newman: `newman run AC-SST.postman_collection.json -e AC-SST.local.postman_environment.json --working-dir docs/postman`

Autenticación de la API: `POST /api/auth/login` devuelve un `token`; envíelo como `Authorization: Bearer <token>`.

## Pruebas

```bash
npm test                    # pruebas unitarias del backend (go test ./...)
npm run lint                # go vet
# Integración: requieren una base PostgreSQL VACÍA dedicada a pruebas (se crean y borran tablas)
TEST_DATABASE_URL=postgres://acsst:clave@localhost:5432/acsst_test?sslmode=disable npm run test:integration
```

- **Unitarias:** validación metodológica (ciclos, hecho final único, niveles de pérdidas, Cinco Porqués sin límite), reglas del asistente (evidencias inexistentes, causas como hipótesis, culpa al trabajador), permisos por rol, política de contraseñas, tokens, validación HTTP y almacenamiento (hash, tamaño máximo, path traversal).
- **Integración** (`backend/tests`): recorre la API real contra PostgreSQL: login y revocación, permisos 403 por rol, separación real/demo, acceso por investigación y enmascaramiento, validación 422, reglas del árbol de causas, seguimiento y eficacia de acciones, exportación a iDempiere (mock) con duplicados 409, asistente en modo demostrativo, PDF, indicadores, CSRF por cookie y persistencia tras reconexión. La base debe llamarse con «test» en el nombre; la prueba se niega a ejecutarse en otra.

## Despliegue y copias de seguridad

El sistema no depende de un proveedor de alojamiento. Requisitos para producción:

1. `APP_ENV=production`, `SEED_DEMO_USERS=false`, `ADMIN_PASSWORD` robusta (o cámbiela en el primer ingreso).
2. HTTPS delante del servicio (proxy inverso o balanceador); `APP_BASE_URL` con la URL pública.
3. PostgreSQL gestionado o propio con `DB_SSLMODE=require`.
4. Volumen persistente para `STORAGE_DIR`.

Copias de seguridad (deben incluir **base de datos y archivos**):

```bash
docker compose exec db pg_dump -U acsst -Fc acsst > respaldo_$(date +%F).dump
docker compose cp app:/data/uploads ./respaldo_uploads_$(date +%F)
# Restauración
docker compose exec -T db pg_restore -U acsst -d acsst --clean < respaldo_AAAA-MM-DD.dump
```

## Cambios respecto de la plantilla

| Plantilla | Cambio | Justificación |
|---|---|---|
| `server/` (Node/Express + MySQL) | Eliminado | Reemplazado por el backend Go + PostgreSQL exigido; mantener dos backends duplicaría la lógica y la superficie de seguridad |
| `apps/ecommerce` (Astro) | Renombrado a `apps/portal` | Se conserva la tecnología Astro; el contenido de comercio electrónico no aplica a AC-SST |
| `apps/admin` (React/Vite) | Reescrito como aplicación web principal | Misma tecnología de la plantilla |
| `apps/pwa` (React/Vite PWA) | Reescrito como app de campo | Misma tecnología; manifest y service worker conservados (no almacena en caché la API) |
| `Dockerfile`, `.gitignore`, `.dockerignore`, `package.json` | Adaptados | Compilan los tres frontends y el binario Go |

## Funcionalidades completadas

- Autenticación, cierre de sesión, recuperación y cambio de contraseña, gestión de usuarios y roles.
- Empresas, áreas y trabajadores (con enmascaramiento de datos personales).
- Registro, edición, búsqueda y filtrado de accidentes; apertura automática de la investigación.
- Investigación: equipo, reconstrucción, factores, conclusiones, recomendaciones, flujo de estados con requisitos de cierre y reapertura motivada, acceso por investigación.
- Evidencias: carga, metadatos, vista previa, descarga y eliminación (archivos fuera de la base).
- Hipótesis y causas con verificación.
- Causalidad de Pérdidas (tablero por niveles), Árbol de Causas (gráfico, hechos vs. hipótesis) y Cinco Porqués (ramificado, sin límite de cinco), con validación metodológica.
- Asistente de IA (Anthropic) y modo demostrativo identificado; revisión humana obligatoria.
- Plan de acciones con jerarquía de controles, seguimiento, evidencia de cumplimiento y verificación de eficacia.
- Informe final PDF versionado con las 13 secciones.
- Tablero de indicadores calculados en PostgreSQL con filtros y vista de tabla.
- Auditoría, integración iDempiere (adaptador de pruebas + cliente REST), OpenAPI/Swagger, Postman, Docker.

## Pendientes y limitaciones

- **iDempiere REST sin probar contra una instancia real** (ver arriba). Solo el adaptador de pruebas está verificado.
- **Correo electrónico**: no hay servicio SMTP; los enlaces de recuperación se muestran al administrador o, fuera de
  producción, en el log del servidor.
- **Asistente de IA real**: implementado con el SDK oficial de Anthropic, pero solo se verificó el modo demostrativo
  (no se usó una clave real durante el desarrollo).
- **Colección de Postman**: validada estructuralmente; falta ejecutarla con Newman en un entorno limpio.
- Sin almacenamiento de objetos (S3 u otro); los archivos se guardan en disco local/volumen.
- La PWA no funciona sin conexión para registrar datos (solo almacena en caché la interfaz).
- Falta una revisión de seguridad externa y pruebas de carga antes de un uso productivo.
