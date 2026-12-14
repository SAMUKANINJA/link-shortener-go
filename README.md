# LinkPulse · Link shortener in Go

[English](#english) · [Português](#português) · [Español](#español)

![CI](https://github.com/SAMUKANINJA/link-shortener-go/actions/workflows/ci.yml/badge.svg)

A link shortener with a click dashboard. One Go program serves the **JSON API**, the **redirects** and a **web interface**, and keeps everything in an **embedded SQLite** file. No external database, no CGO, no JavaScript build step.

**Stack:** Go 1.26 · `net/http` (standard router) · SQLite via `modernc.org/sqlite` (pure Go) · `log/slog` · `go:embed` · vanilla JavaScript + SVG · GitHub Actions (gofmt, vet, race tests, govulncheck)

> Built with AI assistance and reviewed, tested and adjusted by me. The design decisions, the security rules and the tests below are part of the project, not an afterthought.

---

## English

### What it does

- **Shorten links** with a random slug (`aB3xK9p`) or a custom one (`spring-sale`), with optional expiry (1, 7 or 30 days, or any number of hours up to a year).
- **Redirect** with `302` and `Cache-Control: no-store`, so every visit reaches the server and is counted. Expired links answer `410 Gone`.
- **Honest click stats:** clicks per day (zero days included), unique visitors, top referrers and devices. Link previews, crawlers and scripts (`curl`, Slackbot, Googlebot, headless browsers) are counted apart as *bot hits* and kept out of the numbers.
- **Web interface** at `http://localhost:8080`: create, copy and delete links, see the chart, in **English, Portuguese and Spanish**, light and dark.

### Run it (no installer needed)

You only need [Go 1.26 or newer](https://go.dev/dl/). Clone the repository and start it from the source code:

```bash
git clone https://github.com/SAMUKANINJA/link-shortener-go.git
cd link-shortener-go
go run ./cmd/linkpulse
```

Open **http://localhost:8080** in your browser. That's it: the database file `linkpulse.db` is created in the current folder.

To get a single executable instead, build it yourself:

```bash
go build -o linkpulse ./cmd/linkpulse    # Windows: go build -o linkpulse.exe ./cmd/linkpulse
./linkpulse
```

The executable already contains the web interface (`go:embed`), so it runs alone on any machine with the same OS.

### Configuration

Every option is an environment variable (or the flag in brackets):

| Variable | Default | What it does |
| --- | --- | --- |
| `ADDR` (`-addr`) | `127.0.0.1:8080` | Address to listen on. Use `:8080` to accept connections from other machines. |
| `DB_PATH` (`-db`) | `linkpulse.db` | SQLite file. |
| `BASE_URL` (`-base-url`) | built from the request | Public address used in `shortUrl`, e.g. `https://sho.rt`. |
| `API_KEY` | none | When set (16+ characters), every `/api` route needs `Authorization: Bearer <key>`. Redirects stay public. The web interface asks for the key. |
| `TRUST_PROXY` (`-trust-proxy`) | `false` | Read the client address from `X-Forwarded-For`. Turn on only behind your own reverse proxy. |
| `ALLOW_PRIVATE_TARGETS` (`-allow-private`) | `false` | Allow links to `localhost`, private and link-local addresses. |
| `JSON_LOGS` (`-json-logs`) | `false` | Write logs as JSON. |

### Test the API with curl

With the server running in another terminal:

```bash
# 1. Health check
curl -s localhost:8080/healthz
# {"status":"ok"}

# 2. Create a link with a custom slug that expires in 7 days
curl -s -X POST localhost:8080/api/links \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev/doc/","slug":"go-docs","expiresInHours":168}'
# {"slug":"go-docs","url":"https://go.dev/doc/","createdAt":"…","expiresAt":"…","clicks":0,"shortUrl":"http://localhost:8080/go-docs","expired":false}

# 3. Create a link with a random slug
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/a/very/long/path?utm_source=newsletter"}'

# 4. Follow the short link as a phone coming from Hacker News (counts as a click)
curl -s -o /dev/null -w '%{http_code} → %{redirect_url}\n' \
  -A 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile' \
  -e 'https://news.ycombinator.com/item?id=1' \
  localhost:8080/go-docs
# 302 → https://go.dev/doc/

# 5. Follow it with plain curl (counted as a bot hit, not as a click)
curl -s -o /dev/null -w '%{http_code}\n' localhost:8080/go-docs

# 6. Stats for the last 7 days
curl -s 'localhost:8080/api/links/go-docs/stats?days=7'
# {"days":7,"clicks":1,"uniqueVisitors":1,"botHits":1,"daily":[…],"referrers":[{"name":"news.ycombinator.com","clicks":1}],"devices":[{"name":"mobile","clicks":1}]}

# 7. List links (newest first) and read one
curl -s 'localhost:8080/api/links?limit=20&offset=0'
curl -s localhost:8080/api/links/go-docs

# 8. What gets refused
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"http://169.254.169.254/latest/meta-data"}'
# 422 {"error":{"code":"url_private_host","message":"Addresses on private, local or numeric hosts are refused."}}
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com","slug":"go-docs"}'
# 409 {"error":{"code":"slug_taken",…}}

# 9. Delete
curl -s -o /dev/null -w '%{http_code}\n' -X DELETE localhost:8080/api/links/go-docs
# 204
```

With `API_KEY` set, add `-H "Authorization: Bearer $API_KEY"` to every `/api` call.

### API reference

| Method and path | Answer |
| --- | --- |
| `POST /api/links` | `201` with the link. Body: `{"url": "…", "slug": "optional", "expiresInHours": 0}` |
| `GET /api/links?limit=50&offset=0` | `200` `{"items": […], "total": n}` (limit 1–100) |
| `GET /api/links/{slug}` | `200` with the link, or `404` |
| `GET /api/links/{slug}/stats?days=30` | `200` with totals, daily series, referrers and devices (days 1–90) |
| `DELETE /api/links/{slug}` | `204`; the link's clicks are deleted too |
| `GET /{slug}` | `302` to the target, `404` unknown, `410` expired |
| `GET /healthz` | `200` when the database answers |

Errors always look like `{"error": {"code": "slug_taken", "message": "…"}}`, with stable codes the interface translates.

### Architecture

```mermaid
flowchart LR
  B[Browser / curl] -->|HTTP| H[httpapi<br/>router, middleware]
  H --> L[links<br/>rules, no I/O]
  H --> R[ratelimit<br/>token bucket per IP]
  H --> S[store<br/>SQLite, WAL]
  H --> W[web<br/>embedded UI]
  S --> D[(linkpulse.db)]
```

```
cmd/linkpulse/     entry point: configuration, timeouts, graceful shutdown
internal/links/    pure rules: URL and slug validation, slug generation, device and referrer parsing
internal/store/    SQLite access: links, clicks, statistics, visitor hashing
internal/ratelimit token bucket limiter with automatic cleanup and an injectable clock
internal/httpapi/  routes, JSON handling, security headers, logging, panic recovery
web/               index.html, app.js and styles.css, embedded into the binary
```

The rules (`links`) have no database or HTTP code, so they are tested with plain tables of cases. The HTTP layer receives its store, clock and files from outside, so the tests run the real server against a temporary database and move time forward to check expiry and rate limits.

### Security

- **Safe targets only:** `http`/`https` only; addresses with a user name or password are refused; `localhost`, private, link-local, CGNAT and numeric hosts (`http://2130706433`) are refused, so a short link can't send people to an intranet or a cloud metadata address; links to the shortener itself are refused to avoid loops. The server never fetches the target, so there is no server-side request forgery to exploit.
- **Strict input:** body limited to 8 KiB, `Content-Type: application/json` required, unknown fields and trailing data rejected, slugs limited to `[A-Za-z0-9_-]{3,32}` and reserved words (`api`, `assets`, `healthz`…) blocked.
- **Rate limits per client address** for creating, reading and redirecting, with `429` and `Retry-After`. `X-Forwarded-For` is ignored unless `TRUST_PROXY` is on, and then only the address added by your proxy is used.
- **Optional API key** compared in constant time; the key is read from the environment only, so it never shows in the process list.
- **Privacy by design:** IP addresses are never stored. Unique visitors use a SHA-256 hash of IP + browser + day with a random secret kept in the database, so the hash changes every day and can't be reversed with a lookup table. Only the referrer's host is kept, never its full address or query string.
- **Browser hardening:** a strict Content-Security-Policy (no inline or third-party scripts), `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy: no-referrer`. The interface builds every element with `textContent`, never `innerHTML`.
- **Server hardening:** read, write, header and idle timeouts, a header size limit, panic recovery, and a graceful shutdown that finishes requests in flight.

### Tests

```bash
go test -race ./...
```

- `links`: URL rules (including IPv6, IPv4-mapped and decimal or hex addresses), slugs, slug generation, expiry, device and referrer parsing.
- `store`: unique slugs regardless of case, stats with zero days filled in, bots kept apart, clicks deleted with their link, visitor hash salted and changing daily, salt kept across restarts.
- `ratelimit`: burst, refill and cleanup with a fake clock.
- `httpapi`: the full flow (create → redirect → stats), every validation error, expiry with `410`, the API key, rate limiting with `Retry-After`, proxy headers, security headers and the embedded interface.

CI runs `gofmt`, `go vet`, the tests with the race detector, a build and `govulncheck` on every push.

### License

MIT

---

## Português

> Feito com apoio de IA, e revisado, testado e ajustado por mim. As decisões de arquitetura, as regras de segurança e os testes abaixo fazem parte do projeto desde o início.

### O que faz

- **Encurta links** com apelido aleatório (`aB3xK9p`) ou escolhido (`promo-verao`), com validade opcional (1, 7 ou 30 dias, ou qualquer número de horas até um ano).
- **Redireciona** com `302` e `Cache-Control: no-store`, para que toda visita chegue ao servidor e seja contada. Links expirados respondem `410 Gone`.
- **Estatísticas honestas:** cliques por dia (incluindo dias sem clique), visitantes únicos, principais origens e aparelhos. Prévias de link, robôs e scripts (`curl`, Slackbot, Googlebot, navegadores headless) são contados à parte como *acessos de robôs* e ficam fora dos números.
- **Interface web** em `http://localhost:8080`: cria, copia e apaga links e mostra o gráfico, em **inglês, português e espanhol**, nos temas claro e escuro.

### Como rodar (sem instalador)

Basta ter o [Go 1.26 ou mais novo](https://go.dev/dl/). Clone o repositório e rode a partir do código:

```bash
git clone https://github.com/SAMUKANINJA/link-shortener-go.git
cd link-shortener-go
go run ./cmd/linkpulse
```

Abra **http://localhost:8080** no navegador. Pronto: o arquivo do banco `linkpulse.db` é criado na pasta atual.

Para ter um único executável, gere você mesmo:

```bash
go build -o linkpulse ./cmd/linkpulse    # Windows: go build -o linkpulse.exe ./cmd/linkpulse
./linkpulse
```

O executável já leva a interface web dentro dele (`go:embed`), então roda sozinho em qualquer máquina com o mesmo sistema.

### Configuração

Cada opção é uma variável de ambiente (ou a flag entre parênteses):

| Variável | Padrão | O que faz |
| --- | --- | --- |
| `ADDR` (`-addr`) | `127.0.0.1:8080` | Endereço onde escutar. Use `:8080` para aceitar conexões de outras máquinas. |
| `DB_PATH` (`-db`) | `linkpulse.db` | Arquivo SQLite. |
| `BASE_URL` (`-base-url`) | montado a partir da requisição | Endereço público usado em `shortUrl`, por exemplo `https://sho.rt`. |
| `API_KEY` | nenhuma | Quando definida (16+ caracteres), toda rota `/api` exige `Authorization: Bearer <chave>`. Os redirecionamentos continuam públicos. A interface pede a chave. |
| `TRUST_PROXY` (`-trust-proxy`) | `false` | Lê o endereço do cliente em `X-Forwarded-For`. Ligue só atrás do seu próprio proxy reverso. |
| `ALLOW_PRIVATE_TARGETS` (`-allow-private`) | `false` | Permite links para `localhost` e endereços privados. |
| `JSON_LOGS` (`-json-logs`) | `false` | Grava os logs em JSON. |

### Testando a API com curl

Com o servidor rodando em outro terminal:

```bash
# 1. Saúde do serviço
curl -s localhost:8080/healthz

# 2. Cria um link com apelido próprio que expira em 7 dias
curl -s -X POST localhost:8080/api/links \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev/doc/","slug":"go-docs","expiresInHours":168}'

# 3. Cria um link com apelido aleatório
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/um/caminho/bem/longo?utm_source=newsletter"}'

# 4. Abre o link curto como um celular vindo do Hacker News (conta como clique)
curl -s -o /dev/null -w '%{http_code} → %{redirect_url}\n' \
  -A 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile' \
  -e 'https://news.ycombinator.com/item?id=1' \
  localhost:8080/go-docs

# 5. Abre com curl puro (conta como acesso de robô, não como clique)
curl -s -o /dev/null -w '%{http_code}\n' localhost:8080/go-docs

# 6. Estatísticas dos últimos 7 dias
curl -s 'localhost:8080/api/links/go-docs/stats?days=7'

# 7. Lista os links (mais novos primeiro) e lê um
curl -s 'localhost:8080/api/links?limit=20&offset=0'
curl -s localhost:8080/api/links/go-docs

# 8. O que é recusado
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"http://169.254.169.254/latest/meta-data"}'     # 422 url_private_host
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com","slug":"go-docs"}'        # 409 slug_taken

# 9. Apaga
curl -s -o /dev/null -w '%{http_code}\n' -X DELETE localhost:8080/api/links/go-docs   # 204
```

Com `API_KEY` definida, acrescente `-H "Authorization: Bearer $API_KEY"` em toda chamada `/api`. As respostas completas e a referência das rotas estão na [seção em inglês](#api-reference).

### Arquitetura

- `cmd/linkpulse/`: ponto de entrada, configuração, timeouts e desligamento gracioso.
- `internal/links/`: regras puras, sem banco nem HTTP (validação de URL e apelido, geração de apelido, aparelho e origem).
- `internal/store/`: acesso ao SQLite (links, cliques, estatísticas, hash de visitante).
- `internal/ratelimit/`: limitador token bucket por IP, com limpeza automática e relógio injetável.
- `internal/httpapi/`: rotas, JSON, cabeçalhos de segurança, logs e recuperação de pânico.
- `web/`: `index.html`, `app.js` e `styles.css`, embutidos no binário.

As regras não dependem de banco nem de HTTP, então são testadas com tabelas de casos. A camada HTTP recebe banco, relógio e arquivos de fora, e os testes sobem o servidor real com um banco temporário, avançando o relógio para conferir validade e limites.

### Segurança

- **Só destinos seguros:** apenas `http`/`https`; endereços com usuário ou senha são recusados; `localhost`, redes privadas, link-local, CGNAT e hosts numéricos (`http://2130706433`) são recusados, para que um link curto não leve pessoas a uma intranet ou ao endereço de metadados da nuvem; links para o próprio encurtador são recusados para evitar loops. O servidor nunca acessa o destino, então não há SSRF a explorar.
- **Entrada rígida:** corpo limitado a 8 KiB, `Content-Type: application/json` obrigatório, campos desconhecidos e dados sobrando recusados, apelidos limitados a `[A-Za-z0-9_-]{3,32}` e palavras reservadas (`api`, `assets`, `healthz`…) bloqueadas.
- **Limite de requisições por endereço** para criar, ler e redirecionar, com `429` e `Retry-After`. `X-Forwarded-For` é ignorado, a menos que `TRUST_PROXY` esteja ligado, e aí só vale o endereço que o seu proxy acrescentou.
- **Chave de API opcional**, comparada em tempo constante e lida só do ambiente, para não aparecer na lista de processos.
- **Privacidade desde o projeto:** endereços IP nunca são gravados. Visitantes únicos usam um hash SHA-256 de IP + navegador + dia com um segredo aleatório guardado no banco; o hash muda todo dia e não pode ser revertido com tabela pronta. Da origem só fica o host, nunca o endereço completo nem a query string.
- **Proteção no navegador:** Content-Security-Policy rígida (sem scripts inline ou de terceiros), `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy: no-referrer`. A interface monta tudo com `textContent`, nunca `innerHTML`.
- **Proteção no servidor:** timeouts de leitura, escrita, cabeçalho e ociosidade, limite de cabeçalho, recuperação de pânico e desligamento gracioso que termina as requisições em andamento.

### Testes

```bash
go test -race ./...
```

Cobrem as regras de URL (inclusive IPv6, IPv4 mapeado e formatos decimal e hexadecimal), apelidos, validade, aparelho e origem; o banco (apelido único sem diferenciar maiúsculas, estatísticas com dias zerados, robôs à parte, cliques apagados junto com o link, hash diário com segredo que sobrevive a reinícios); o limitador com relógio falso; e o fluxo HTTP completo (criar → redirecionar → estatísticas), cada erro de validação, `410`, chave de API, `429` com `Retry-After`, cabeçalhos de proxy e de segurança e a interface embutida. O CI roda `gofmt`, `go vet`, os testes com detector de corrida, o build e o `govulncheck` a cada push.

### Licença

MIT

---

## Español

> Hecho con apoyo de IA, y revisado, probado y ajustado por mí. Las decisiones de arquitectura, las reglas de seguridad y las pruebas de abajo forman parte del proyecto desde el principio.

### Qué hace

- **Acorta enlaces** con un alias aleatorio (`aB3xK9p`) o propio (`oferta-verano`), con caducidad opcional (1, 7 o 30 días, o cualquier número de horas hasta un año).
- **Redirige** con `302` y `Cache-Control: no-store`, para que cada visita llegue al servidor y se cuente. Los enlaces caducados responden `410 Gone`.
- **Estadísticas honestas:** clics por día (incluidos los días sin clics), visitantes únicos, principales orígenes y dispositivos. Las vistas previas de enlaces, los rastreadores y los scripts (`curl`, Slackbot, Googlebot, navegadores headless) se cuentan aparte como *visitas de bots* y quedan fuera de los números.
- **Interfaz web** en `http://localhost:8080`: crea, copia y elimina enlaces y muestra el gráfico, en **inglés, portugués y español**, con tema claro y oscuro.

### Cómo ejecutarlo (sin instalador)

Solo necesitas [Go 1.26 o más reciente](https://go.dev/dl/). Clona el repositorio y ejecútalo desde el código:

```bash
git clone https://github.com/SAMUKANINJA/link-shortener-go.git
cd link-shortener-go
go run ./cmd/linkpulse
```

Abre **http://localhost:8080** en el navegador. Listo: el archivo de base de datos `linkpulse.db` se crea en la carpeta actual.

Para tener un único ejecutable, compílalo tú mismo:

```bash
go build -o linkpulse ./cmd/linkpulse    # Windows: go build -o linkpulse.exe ./cmd/linkpulse
./linkpulse
```

El ejecutable ya incluye la interfaz web (`go:embed`), así que funciona solo en cualquier máquina con el mismo sistema.

### Configuración

Cada opción es una variable de entorno (o la flag entre paréntesis):

| Variable | Valor por defecto | Qué hace |
| --- | --- | --- |
| `ADDR` (`-addr`) | `127.0.0.1:8080` | Dirección donde escuchar. Usa `:8080` para aceptar conexiones de otras máquinas. |
| `DB_PATH` (`-db`) | `linkpulse.db` | Archivo SQLite. |
| `BASE_URL` (`-base-url`) | se construye a partir de la petición | Dirección pública usada en `shortUrl`, por ejemplo `https://sho.rt`. |
| `API_KEY` | ninguna | Si se define (16+ caracteres), toda ruta `/api` exige `Authorization: Bearer <clave>`. Las redirecciones siguen siendo públicas. La interfaz pide la clave. |
| `TRUST_PROXY` (`-trust-proxy`) | `false` | Lee la dirección del cliente en `X-Forwarded-For`. Actívalo solo detrás de tu propio proxy inverso. |
| `ALLOW_PRIVATE_TARGETS` (`-allow-private`) | `false` | Permite enlaces a `localhost` y direcciones privadas. |
| `JSON_LOGS` (`-json-logs`) | `false` | Escribe los logs en JSON. |

### Probar la API con curl

Con el servidor en marcha en otra terminal:

```bash
# 1. Estado del servicio
curl -s localhost:8080/healthz

# 2. Crea un enlace con alias propio que caduca en 7 días
curl -s -X POST localhost:8080/api/links \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev/doc/","slug":"go-docs","expiresInHours":168}'

# 3. Crea un enlace con alias aleatorio
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/una/ruta/muy/larga?utm_source=newsletter"}'

# 4. Abre el enlace corto como un móvil que viene de Hacker News (cuenta como clic)
curl -s -o /dev/null -w '%{http_code} → %{redirect_url}\n' \
  -A 'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile' \
  -e 'https://news.ycombinator.com/item?id=1' \
  localhost:8080/go-docs

# 5. Ábrelo con curl simple (cuenta como visita de bot, no como clic)
curl -s -o /dev/null -w '%{http_code}\n' localhost:8080/go-docs

# 6. Estadísticas de los últimos 7 días
curl -s 'localhost:8080/api/links/go-docs/stats?days=7'

# 7. Lista los enlaces (los más nuevos primero) y lee uno
curl -s 'localhost:8080/api/links?limit=20&offset=0'
curl -s localhost:8080/api/links/go-docs

# 8. Lo que se rechaza
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"http://169.254.169.254/latest/meta-data"}'     # 422 url_private_host
curl -s -X POST localhost:8080/api/links -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com","slug":"go-docs"}'        # 409 slug_taken

# 9. Elimina
curl -s -o /dev/null -w '%{http_code}\n' -X DELETE localhost:8080/api/links/go-docs   # 204
```

Con `API_KEY` definida, añade `-H "Authorization: Bearer $API_KEY"` a cada llamada `/api`. Las respuestas completas y la referencia de rutas están en la [sección en inglés](#api-reference).

### Arquitectura

- `cmd/linkpulse/`: punto de entrada, configuración, timeouts y apagado ordenado.
- `internal/links/`: reglas puras, sin base de datos ni HTTP (validación de URL y alias, generación de alias, dispositivo y origen).
- `internal/store/`: acceso a SQLite (enlaces, clics, estadísticas, hash de visitante).
- `internal/ratelimit/`: limitador token bucket por IP, con limpieza automática y reloj inyectable.
- `internal/httpapi/`: rutas, JSON, cabeceras de seguridad, logs y recuperación de pánicos.
- `web/`: `index.html`, `app.js` y `styles.css`, incrustados en el binario.

Las reglas no dependen de base de datos ni de HTTP, así que se prueban con tablas de casos. La capa HTTP recibe la base de datos, el reloj y los archivos desde fuera, y las pruebas levantan el servidor real con una base temporal, adelantando el reloj para comprobar caducidad y límites.

### Seguridad

- **Solo destinos seguros:** solo `http`/`https`; se rechazan direcciones con usuario o contraseña; se rechazan `localhost`, redes privadas, link-local, CGNAT y hosts numéricos (`http://2130706433`), para que un enlace corto no lleve a nadie a una intranet o a la dirección de metadatos de la nube; se rechazan enlaces al propio acortador para evitar bucles. El servidor nunca accede al destino, así que no hay SSRF que explotar.
- **Entrada estricta:** cuerpo limitado a 8 KiB, `Content-Type: application/json` obligatorio, campos desconocidos y datos sobrantes rechazados, alias limitados a `[A-Za-z0-9_-]{3,32}` y palabras reservadas (`api`, `assets`, `healthz`…) bloqueadas.
- **Límite de peticiones por dirección** para crear, leer y redirigir, con `429` y `Retry-After`. `X-Forwarded-For` se ignora salvo que `TRUST_PROXY` esté activo, y entonces solo vale la dirección que añadió tu proxy.
- **Clave de API opcional**, comparada en tiempo constante y leída solo del entorno, para que no aparezca en la lista de procesos.
- **Privacidad desde el diseño:** las direcciones IP nunca se guardan. Los visitantes únicos usan un hash SHA-256 de IP + navegador + día con un secreto aleatorio guardado en la base; el hash cambia cada día y no se puede revertir con tablas precalculadas. Del origen solo se guarda el host, nunca la dirección completa ni la query string.
- **Protección en el navegador:** Content-Security-Policy estricta (sin scripts inline ni de terceros), `X-Frame-Options: DENY`, `nosniff`, `Referrer-Policy: no-referrer`. La interfaz construye todo con `textContent`, nunca `innerHTML`.
- **Protección en el servidor:** timeouts de lectura, escritura, cabeceras e inactividad, límite de cabeceras, recuperación de pánicos y apagado ordenado que termina las peticiones en curso.

### Pruebas

```bash
go test -race ./...
```

Cubren las reglas de URL (incluidas IPv6, IPv4 mapeada y formatos decimal y hexadecimal), alias, caducidad, dispositivo y origen; la base de datos (alias único sin distinguir mayúsculas, estadísticas con días en cero, bots aparte, clics borrados junto con el enlace, hash diario con secreto que sobrevive a reinicios); el limitador con reloj falso; y el flujo HTTP completo (crear → redirigir → estadísticas), cada error de validación, `410`, clave de API, `429` con `Retry-After`, cabeceras de proxy y de seguridad y la interfaz incrustada. El CI ejecuta `gofmt`, `go vet`, las pruebas con detector de carreras, el build y `govulncheck` en cada push.

### Licencia

MIT
