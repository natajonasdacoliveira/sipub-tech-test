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
  "data": [
    {"id": 1, "title": "Filme A", "year": "2020"},
    {"id": 2, "title": "Filme B", "year": "2021"}
  ],
  "next_cursor": 2,
  "total": 50
}
```

| Campo         | Tipo   | Descrição                                      |
|---------------|--------|------------------------------------------------|
| `data`        | array  | Lista de filmes da página atual.               |
| `next_cursor` | int    | ID do último filme retornado. Use como `cursor` na próxima requisição. Se `null`, não há mais páginas. |
| `total`       | int    | Número total de filmes (estimativa ou contagem exata). |

### Exemplos

Primeira página:

```bash
curl -X GET 'http://localhost:8080/v1/movies/?limit=10'
```

Próxima página:

```bash
curl -X GET 'http://localhost:8080/v1/movies/?cursor=10&limit=10'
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

- O cursor é o campo `id` (numérico e indexado), garantindo ordenação consistente
- A ordenação é ascendente por `id` (já implementada no adapter MongoDB)
- No DynamoDB, o cursor é mapeado para `ExclusiveStartKey` com o sort key `id`
- O campo `total` usa o método `Count()` já existente em `MovieRepository`
- A paginação é *keyset-based* (cursor): mais eficiente que `OFFSET` tradicional, pois não requer a contagem de registros anteriores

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

Na inicialização do Movies Service:

1. Conecta ao MongoDB.
2. Garante índices (índice único em `movies.id`).
3. Verifica se a coleção `movies` já possui documentos.
4. Se vazia, carrega [`movies.json`](movies.json).
5. Valida registros (positivo, não vazio, 4 dígitos).
6. Insere com índice único em `movies.id`.
7. Usa `seed_locks` para evitar seeding duplicado em escala.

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

## Observações e Trade-offs

- **API Gateway não acessa MongoDB diretamente.** Todo dado passa pelo contrato gRPC.
- **Movies Service é dono da persistência e lógica de negócio.** Domínio e aplicação dependem apenas de portas.
- **POST/DELETE síncronos por padrão**, com transações MongoDB.
- **Modo event-driven opcional** troca POST/DELETE para `202 Accepted` via RabbitMQ (outbox + worker).
- **Modo DynamoDB opcional** mantém as mesmas portas de repositório e troca apenas o adaptador.
- **MongoDB como replica set single-node** para habilitar transações multi-documento.
- **Manifests Kubernetes** inclusos como exemplo opcional de deploy.


