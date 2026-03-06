# Rate Limiter em Go

Rate Limiter implementado como middleware HTTP em Go, com persistência em Redis e padrão Strategy para troca de backend.

## Arquitetura

```
cmd/server/main.go           -> Entrypoint (composição e inicialização)
configs/config.go            -> Carregamento de variáveis de ambiente (Viper)
internal/
  entity/                    -> Tipos de domínio (LimiterConfig)
  usecase/                   -> Lógica de negócio (RateLimiter.Allow)
  infra/
    storage/                 -> Interface Storage (Strategy) + implementações
      storage.go             -> Interface (contrato)
      redis_storage.go       -> Implementação Redis
      memory_storage.go      -> Implementação in-memory (testes)
    web/                     -> Camada HTTP
      middleware.go          -> Middleware rate limiter
      handler.go             -> Handlers
```

**Fluxo de dependências (Clean Architecture):**

```
HTTP Request -> Middleware (web) -> RateLimiter (usecase) -> Storage (interface)
                                                                |
                                                         RedisStorage (infra)
```

O usecase depende apenas da interface `Storage`, nunca da implementação concreta.

## Padrão Strategy

A interface `Storage` define o contrato de persistência:

```go
type Storage interface {
    Increment(ctx context.Context, key string, window time.Duration) (int64, error)
    IsBlocked(ctx context.Context, key string) (bool, error)
    Block(ctx context.Context, key string, duration time.Duration) error
    Reset(ctx context.Context, key string) error
}
```

### Como trocar o backend de persistência

1. Crie uma nova struct que implemente `Storage` (ex: `MongoStorage`, `DynamoStorage`)
2. No `cmd/server/main.go`, substitua `storage.NewRedisStorage(...)` pela sua implementação
3. Nenhuma outra alteração é necessária — usecase e middleware não mudam

## Configuração

Variáveis de ambiente (configuradas via `.env` ou diretamente):

| Variável | Default | Descrição |
|---|---|---|
| `REDIS_ADDR` | `redis:6379` | Endereço do Redis |
| `REDIS_PASSWORD` | `` | Senha do Redis |
| `REDIS_DB` | `0` | Database do Redis |
| `RATE_LIMIT_IP_MAX` | `10` | Máx. requisições por segundo por IP |
| `RATE_LIMIT_TOKEN_MAX` | `100` | Máx. requisições por segundo por token (default) |
| `RATE_LIMIT_IP_BLOCK_DURATION` | `300` | Tempo de bloqueio por IP (segundos) |
| `RATE_LIMIT_TOKEN_BLOCK_DURATION` | `300` | Tempo de bloqueio por token (segundos) |
| `RATE_LIMIT_WINDOW` | `1` | Janela de tempo do rate limit (segundos) |
| `WEB_SERVER_PORT` | `8080` | Porta do servidor HTTP |

### Tokens com limites individuais

Por padrão, todos os tokens compartilham o mesmo limite definido em `RATE_LIMIT_TOKEN_MAX`.
Para dar a um token específico um limite diferente, adicione uma variável de ambiente
com o nome do token no `.env` ou no `docker-compose.yml`:

```env
# .env
RATE_LIMIT_TOKEN_MAX=100                # limite default: 100 req/s para qualquer token
RATE_LIMIT_TOKEN_abc123=200             # token "abc123" tem limite próprio: 200 req/s
RATE_LIMIT_TOKEN_premium=500            # token "premium" tem limite próprio: 500 req/s
```

Ou via `docker-compose.yml`:

```yaml
services:
  app:
    environment:
      - RATE_LIMIT_TOKEN_abc123=200
      - RATE_LIMIT_TOKEN_premium=500
```

**Como funciona na prática:**

1. Cliente envia requisição com header `API_KEY: abc123`
2. O servidor identifica o token `abc123` e busca seu limite nas configurações
3. Se encontra (`200`), usa esse limite. Se não encontra, usa o default (`RATE_LIMIT_TOKEN_MAX`)
4. O limite do token sempre tem precedência sobre o limite por IP

## Como executar

### Com Docker Compose (recomendado)

```bash
docker compose up --build
```

A aplicação estará disponível em `http://localhost:8080`.

### Parar

```bash
docker compose down
```

## Como testar

### Via Docker Compose (recomendado)

```bash
# Rodar todos os testes (unitarios + integracao)
docker compose run --rm app go test ./...

# Rodar com output detalhado
docker compose run --rm app go test -v ./...

# Rodar apenas testes unitarios do rate limiter
docker compose run --rm app go test -v ./internal/usecase/...

# Rodar apenas testes do middleware HTTP
docker compose run --rm app go test -v ./internal/infra/web/...

# Rodar apenas testes de integracao (end-to-end)
docker compose run --rm app go test -v ./test/...

# Rodar apenas testes do storage (Redis + Memory)
docker compose run --rm app go test -v ./internal/infra/storage/...
```

### Localmente (com Go instalado)

```bash
go test ./...
```

### Suites de teste

| Suite | Pacote | O que valida |
| --- | --- | --- |
| Unitarios (usecase) | `./internal/usecase/...` | Limites por IP e token, precedencia Token > IP, bloqueio temporario, tokens com limites individuais |
| Unitarios (storage) | `./internal/infra/storage/...` | Incremento, bloqueio/desbloqueio e reset para Redis (miniredis) e Memory |
| Unitarios (middleware) | `./internal/infra/web/...` | Middleware HTTP, extracao de IP, resposta 429 com mensagem correta |
| Integracao | `./test/...` | Fluxo completo HTTP com Chi router, todos os cenarios end-to-end |

## Exemplos de uso

### Request normal

```bash
curl -v http://localhost:8080/
```

### Request com token

```bash
curl -v -H "API_KEY: abc123" http://localhost:8080/
```

### Request bloqueada (429)

```bash
# Enviar requisições além do limite
for i in $(seq 1 15); do
  curl -s -o /dev/null -w "%{http_code}\n" http://localhost:8080/
done
```

## Regras de negócio

1. **Limitação por IP**: Restringe requisições por segundo por endereço IP
2. **Limitação por Token**: Restringe requisições por segundo baseado no header `API_KEY`
3. **Precedência**: Quando o header `API_KEY` está presente, o limite do token é usado (limite do IP é ignorado)
4. **Bloqueio**: Ao exceder o limite, o IP/token fica bloqueado pelo tempo configurado. Resposta: HTTP 429 com mensagem `you have reached the maximum number of requests or actions allowed within a certain time frame`
