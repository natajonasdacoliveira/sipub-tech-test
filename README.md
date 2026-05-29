# Sipub Tech Movies API

## Visão Geral

Sistema de microsserviços em Go para um CRUD de filmes (teste técnico). A API pública é REST, o contrato interno entre serviços é gRPC/Protocol Buffers, e o MongoDB é de propriedade exclusiva do Movies Service.

```text
Client -> API Gateway REST -> Movies Service gRPC -> MongoDB
```

A arquitetura segue o padrão **Ports & Adapters (Hexagonal Architecture)**:
- **API Gateway** — adaptador HTTP (REST) que se comunica com o domínio via porta `MoviesClient` e adaptador gRPC
- **Movies Service** — domínio + aplicação + portas de repositório, implementadas por adaptadores concretos (MongoDB, DynamoDB)

## Início Rápido

```bash
docker compose up --build
```

Em outro terminal:

```bash
curl http://localhost:8080/ready
curl http://localhost:8080/v1/movies/
./scripts/smoke.sh
```

## Tecnologias

- Go 1.23
- Gin (roteador HTTP)
- gRPC e Protocol Buffers (contrato interno)
- MongoDB driver oficial Go (persistência padrão)
- RabbitMQ (modo async opcional)
- LocalStack/DynamoDB (adaptador de armazenamento opcional)
- Docker Compose (infraestrutura local)
- Swagger UI via `swaggo/gin-swagger`
- Testify para mocks e asserções
- `sony/gobreaker` circuit breaker (resiliência)

## Infraestrutura

### Topologia Docker Compose

O arquivo [`docker-compose.yml`](docker-compose.yml) define a stack padrão com três serviços:

| Container       | Função                                    | Porta(s)        |
|-----------------|-------------------------------------------|-----------------|
| `api-gateway`   | Proxy REST → gRPC, circuit breaker, rate limiter | `8080` (HTTP)  |
| `movies-service`| Lógica de negócio, persistência, seeding, workers | `50051` (gRPC)  |
| `mongodb`       | Banco de dados (replica set single-node)  | `27017`         |

### Fluxo de Dados

```
Cliente
  ↓ HTTP/JSON :8080
api-gateway
  ↓ gRPC :50051  (com deadlines, retry, circuit breaker)
movies-service
  ↓ driver MongoDB
mongodb (replica set rs0)
```

O MongoDB roda como **replica set de nó único** (`rs0`) para habilitar *transações multi-documento*, usadas para proteger operações de escrita + idempotência + jobs de forma atômica.

### Inicialização (Bootstrap)

O **movies-service** ao iniciar:

1. Conecta ao MongoDB
2. Garante a criação de índices (índice único em `movies.id`)
3. Verifica se a coleção `movies` já possui documentos
4. Se vazia, carrega o arquivo [`movies.json`](movies.json)
5. Valida cada registro (ID positivo, título não vazio, ano com 4 dígitos)
6. Insere em lote com `InsertMany` (duplicatas ignoradas)
7. Usa a coleção `seed_locks` com `FindOneAndUpdate` atômico para evitar seeding duplicado em cenários de escala horizontal

### Rede e Descoberta

- Os containers se comunicam pela rede interna do Compose
- O `api-gateway` descobre o `movies-service` pelo nome DNS `movies-service:50051`
- Health checks sequenciais: `mongodb → movies-service → api-gateway`

### Variáveis de Ambiente

Documentadas em [.env.example](.env.example). Os arquivos Compose fornecem valores padrão locais, então copiar o arquivo é opcional.

### Modo Event-Driven (RabbitMQ)

Com RabbitMQ, POST e DELETE retornam `202 Accepted` com um job ID durável:

```bash
docker compose -f docker-compose.yml -f docker-compose.event.yml up --build
```

Nesse modo:
- O `api-gateway` muda para `WRITE_MODE=async`
- O `movies-service` publica comandos no RabbitMQ via outbox pattern (eventual consistency)
- Um worker interno consome comandos, processa com retry/backoff e atualiza o job

### Modo DynamoDB (LocalStack)

```bash
STORAGE_PROVIDER=dynamodb docker compose --profile dynamodb up --build
```

Nesse modo:
- O `movies-service` usa o adaptador DynamoDB em vez do MongoDB
- O `localstack` é iniciado (perfil `dynamodb`)
- A mesma interface `MovieRepository` é implementada por [`movies-service/internal/adapters/dynamodb/movie_repository.go`](movies-service/internal/adapters/dynamodb/movie_repository.go), usando `Scan` para listagem e `PutItem` condicional para criação

## Paginação por Cursor

O endpoint `GET /v1/movies/` suporta paginação baseada em cursor para navegação eficiente em grandes coleções.

### Comportamento

| Parâmetro | Tipo   | Obrigatório | Descrição                                         |
|-----------|--------|-------------|---------------------------------------------------|
| `cursor`  | int    | Não         | ID do último filme da página anterior. Se omitido, retorna a primeira página. |
| `limit`   | int    | Não         | Número máximo de filmes por página (padrão: 20, máximo: 100). |

### Resposta

```json
{
  "movies": [
    {"id": 8, "title": "Edison Kinetoscopic Record of a Sneeze (1894)", "year": "1894"},
    {"id": 10, "title": "La sortie des usines Lumière (1895)", "year": "1895"}
  ],
  "next_cursor": 10
}
```

| Campo         | Tipo   | Descrição                                      |
|---------------|--------|------------------------------------------------|
| `movies`      | array  | Lista de filmes da página atual.               |
| `next_cursor` | int    | ID do último filme retornado. Use como `cursor` na próxima requisição. `0` indica última página. |

> Nota: não há campo `total` por design — em coleções grandes, contar é caro e desnecessário para navegação cursor-based.

### Exemplos

Primeira página:

```bash
curl -X GET 'http://localhost:8080/v1/movies/?limit=10'
```

Próxima página:

```bash
curl -X GET 'http://localhost:8080/v1/movies/?cursor=10&limit=10'
```

### Testando a Paginação

Com 28.451 filmes e `limit=100`, são **285 páginas**:

```bash
# Primeira página
curl -s 'http://localhost:8080/v1/movies/?limit=5' | jq .

# Segunda página (usar o next_cursor da resposta anterior)
curl -s 'http://localhost:8080/v1/movies/?cursor=15175&limit=5' | jq .

# Última página (next_cursor=0 indica fim)
curl -s 'http://localhost:8080/v1/movies/?cursor=6510954&limit=100' | jq .
```

### Fluxo Interno

```
Cliente
  ↓ GET /v1/movies/?cursor=10&limit=20
API Gateway
  ↓ gRPC ListMoviesRequest { context, cursor: 10, limit: 20 }
Movies Service
  ↓ movie_repository.List(ctx, cursor, limit)
MongoDB: db.movies.find({ id: { $gt: cursor } }).sort({ id: 1 }).limit(limit)
DynamoDB: Scan com ExclusiveStartKey e Limit
```

### Notas de Implementação

- O cursor é o campo `id` (int64, indexado), garantindo ordenação consistente
- A ordenação é ascendente por `id`
- No MongoDB, a query usa `{ id: { $gt: cursor } }` com `.sort({ id: 1 }).limit(limit + 1)` — o registro extra detecta se há próxima página, e é descartado na resposta
- No DynamoDB, o cursor é mapeado para `ExclusiveStartKey` com ordenação em memória (DynamoDB Scan não garante ordem por padrão)
- `next_cursor = 0` indica última página (sem mais registros)
- Não há endpoint de contagem total — paginação cursor-based não precisa de `total` para funcionar

## Endpoints da API

### REST (API Gateway — `:8080`)

| Método   | Rota             | Descrição                          | Códigos de resposta            |
|----------|------------------|------------------------------------|--------------------------------|
| `GET`    | `/health`        | Health check do processo           | `200`                          |
| `GET`    | `/ready`         | Readiness (conectividade gRPC)     | `200` / `503`                  |
| `GET`    | `/v1/movies/`    | Listar filmes (paginado)           | `200`                          |
| `GET`    | `/v1/movies/:id` | Obter filme por ID                 | `200` / `404` / `400`          |
| `POST`   | `/v1/movies/`    | Criar filme (sync ou async)        | `201` / `202` / `400` / `409`  |
| `DELETE` | `/v1/movies/:id` | Remover filme (sync ou async)      | `204` / `202` / `404`          |
| `GET`    | `/v1/jobs/:id`   | Consultar status de job async      | `200` / `404`                  |
| `GET`    | `/swagger/*any`  | Swagger UI                         | `200`                          |

### gRPC (Movies Service — `:50051`)

```protobuf
service MoviesService {
  rpc ListMovies(ListMoviesRequest) returns (ListMoviesResponse);
  rpc GetMovie(GetMovieRequest) returns (MovieResponse);
  rpc CreateMovie(CreateMovieRequest) returns (MovieResponse);
  rpc DeleteMovie(DeleteMovieRequest) returns (DeleteMovieResponse);
  rpc SubmitCreateMovie(CreateMovieRequest) returns (JobResponse);
  rpc SubmitDeleteMovie(DeleteMovieRequest) returns (JobResponse);
  rpc GetJob(GetJobRequest) returns (JobResponse);
  rpc HealthCheck(HealthCheckRequest) returns (HealthCheckResponse);
}
```

## Contrato gRPC

O contrato Protocol Buffers é centralizado em [`proto/movies.proto`](proto/movies.proto). Os arquivos Go gerados estão commitados em [`gen/go/movies`](gen/go/movies), eliminando a necessidade de instalar `protoc`.

O API Gateway envia campos `RequestContext` para:

- `request_id` — identificador único da requisição (propagado em metadados gRPC)
- `idempotency_key` — chave para idempotência em POST e DELETE

### Serviço gRPC

```protobuf
service MoviesService {
  rpc ListMovies(ListMoviesRequest) returns (ListMoviesResponse);
  rpc GetMovie(GetMovieRequest) returns (MovieResponse);
  rpc CreateMovie(CreateMovieRequest) returns (MovieResponse);
  rpc DeleteMovie(DeleteMovieRequest) returns (DeleteMovieResponse);
  rpc SubmitCreateMovie(CreateMovieRequest) returns (JobResponse);
  rpc SubmitDeleteMovie(DeleteMovieRequest) returns (JobResponse);
  rpc GetJob(GetJobRequest) returns (JobResponse);
  rpc HealthCheck(HealthCheckRequest) returns (HealthCheckResponse);
}
```

## Seeding do Banco

O dataset [`movies.json`](movies.json) contém **28.451 filmes** reais (1894–2024) com IDs numéricos, títulos e anos.

Na inicialização do Movies Service:

1. Conecta ao MongoDB.
2. Garante índices (índice único em `movies.id`).
3. Verifica se a coleção `movies` já possui documentos.
4. Se vazia, carrega [`movies.json`](movies.json) (~2,8 MB, 28.451 registros).
5. Valida registros (positivo, não vazio, 4 dígitos).
6. Insere em lote com `InsertMany` e `SetOrdered(false)` — duplicatas são ignoradas.
7. Usa `seed_locks` (coleção `seed_locks` com `FindOneAndUpdate` atômico) para evitar seeding duplicado em cenários de escala horizontal.
8. Timeout de bootstrap: **5 minutos** para comportar o volume grande de dados.

> Os IDs não são sequenciais — há gaps naturais entre os filmes. A paginação por cursor lida corretamente com isso.

## Confiabilidade e Tratamento de Falhas

- **gRPC deadlines**: Gateway usa timeouts por rota: list 2s, get 1s, writes 3s.
- **Política de retry**: Gateway repete códigos gRPC transientes com backoff exponencial e jitter.
- **Idempotência**: POST e DELETE suportam `Idempotency-Key`; o Movies Service armazena hashes de requisição e respostas completas.
- **Circuit breaker**: Gateway abre após falhas repetidas do Movies Service e retorna `503`.
- **Request IDs**: Gateway aceita ou gera `X-Request-ID`, retorna ao cliente e propaga via metadados gRPC.
- **Health/readiness**: Gateway expõe `/health` (processo) e `/ready` (conectividade gRPC); Movies Service expõe `HealthCheck` gRPC.
- **Desligamento gracioso**: Ambos os serviços tratam `SIGINT`/`SIGTERM` para drenar requisições pendentes.
- **Workers**: Workers de job atomically lock tarefas pendentes e fazem retry com backoff em falhas transientes.

## Padrões de Código

### Estrutura de Pacotes (Ports & Adapters)

```
internal/
  domain/       # Entidades e regras de negócio (sem dependências externas)
  ports/        # Interfaces (contratos) que o domínio espera
  application/  # Casos de uso (orquestra portas)
  adapters/     # Implementações concretas (HTTP, gRPC, MongoDB, DynamoDB, RabbitMQ)
  bootstrap/    # Inicialização e injeção de dependências
  config/       # Configuração via variáveis de ambiente
  resilience/   # Backoff, jitter, circuit breaker
```

### Convenções

- **Interface no consumidor**: as portas ficam em `internal/ports/` e são implementadas pelos adaptadores
- **Domain sem dependências**: o pacote `domain` não importa drivers, frameworks ou bibliotecas externas
- **Repositório transacional**: `Transactor` abstrai transações MongoDB; `WithTransactor` injeta no service
- **Construtor funcional**: `NewService().WithClock().WithOutbox()` para composição opcional
- **Idempotência no middleware**: a chave é extraída no handler HTTP e propagada até o repositório
- **Testes com in-memory**: `memoryMovieRepo` implementa `MovieRepository` sem mock externo

## Testes

O repositório usa um único módulo Go. Execute os testes com:

```bash
go test ./...
```

Sem Go instalado localmente, use Docker:

```bash
docker run --rm -v "$PWD":/workspace -w /workspace golang:1.23-bookworm go test ./...
```

Execute o script de smoke contra a stack em execução:

```bash
./scripts/smoke.sh
```

Testes de integração com tag específica:

```bash
go test -tags=integration ./tests/integration
```

Testes de integração via Docker:

```bash
docker run --rm --network host -v "$PWD":/workspace -w /workspace golang:1.23-bookworm go test -tags=integration ./tests/integration
```

Cobertura:

- Movies Service: testes unitários com repositórios in-memory e com `testify/mock`.
- API Gateway: testes de handler com `MoviesClient` mockado.
- Resiliência: testes de retry e circuit breaker.
- Integração: cobertura smoke HTTP contra a stack Compose.

## Kubernetes

Manifests opcionais em [k8s](k8s). Valide localmente com:

```bash
./scripts/validate-k8s.sh
```

O script usa `kubeconform` local ou Docker, com fallback para `kubectl --dry-run=client`.

## Estrutura do Projeto

```text
api-gateway/
  cmd/api
  internal/adapters/http
  internal/adapters/grpc
  internal/bootstrap
  internal/config
  internal/domain
  internal/ports
  internal/resilience

movies-service/
  cmd/movies
  internal/adapters/dynamodb
  internal/adapters/grpc
  internal/adapters/mongodb
  internal/adapters/rabbitmq
  internal/adapters/seed
  internal/adapters/worker
  internal/application
  internal/bootstrap
  internal/config
  internal/domain
  internal/ports
  internal/resilience

k8s/
proto/
gen/go/movies/
scripts/
tests/integration/
```

## Configuração por Ambiente

Todas as configurações expostas via variáveis de ambiente, com defaults sensíveis:

| Variável            | Default          | Descrição                                |
|---------------------|------------------|------------------------------------------|
| `HTTP_PORT`         | `8080`           | Porta do API Gateway                     |
| `GRPC_PORT`         | `50051`          | Porta gRPC do Movies Service             |
| `STORAGE_PROVIDER`  | `mongodb`        | `mongodb` ou `dynamodb`                  |
| `WRITE_MODE`        | `sync`           | `sync` ou `async` (via RabbitMQ)         |
| `LOG_LEVEL`         | `info`           | Nível de log                             |

Crie um arquivo `.env` para sobrescrever:

```bash
echo "HTTP_PORT=9090" >> .env
docker compose up --build  # agora roda na :9090
```

## Observações e Trade-offs

- **API Gateway não acessa MongoDB diretamente.** Todo dado passa pelo contrato gRPC.
- **Movies Service é dono da persistência e lógica de negócio.** Domínio e aplicação dependem apenas de portas.
- **POST/DELETE síncronos por padrão**, com transações MongoDB.
- **Modo event-driven opcional** troca POST/DELETE para `202 Accepted` via RabbitMQ (outbox + worker).
- **Modo DynamoDB opcional** mantém as mesmas portas de repositório e troca apenas o adaptador.
- **MongoDB como replica set single-node** para habilitar transações multi-documento.
- **Manifests Kubernetes** inclusos como exemplo opcional de deploy.
- **Dataset de 28.451 filmes** permite demonstrar paginação real com múltiplas páginas (285 páginas com limit=100).
- **Cursor = Movie ID (int64)** em vez de token opaco — mais simples, funciona com índices nativos do MongoDB (`$gt`) e DynamoDB (`ExclusiveStartKey`).
- **Sem total count** na resposta de listagem — contar 28K documentos a cada requisição seria caro; paginação cursor-based não precisa de total.


