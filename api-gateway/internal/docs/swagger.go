package docs

import "github.com/swaggo/swag"

const docTemplate = `{
  "swagger": "2.0",
  "info": {
    "description": "API REST do Sipub Tech Movies — catálogo de filmes com suporte a operações síncronas e assíncronas.",
    "title": "Sipub Tech Movies API",
    "version": "1.0.0"
  },
  "host": "{{.Host}}",
  "basePath": "/",
  "schemes": ["http"],
  "paths": {
    "/": {
      "get": {
        "summary": "Índice da API",
        "responses": {
          "200": {"description": "Índice de rotas da API", "schema": {"$ref": "#/definitions/IndexResponse"}}
        }
      }
    },
    "/health": {
      "get": {
        "summary": "Saúde do processo",
        "responses": {
          "200": {"description": "Processo está vivo", "schema": {"$ref": "#/definitions/HealthResponse"}}
        }
      }
    },
    "/ready": {
      "get": {
        "summary": "Verificação de disponibilidade",
        "responses": {
          "200": {"description": "Gateway consegue alcançar o movies service", "schema": {"$ref": "#/definitions/ReadyResponse"}},
          "503": {"description": "Movies service indisponível", "schema": {"$ref": "#/definitions/Error"}}
        }
      }
    },
	"/v1/movies/": {
		"get": {
        "summary": "Listar filmes (com paginação por cursor)",
        "parameters": [
          {"name": "X-Request-ID", "in": "header", "type": "string", "required": false, "description": "ID de rastreamento da requisição"},
          {"name": "cursor", "in": "query", "type": "integer", "required": false, "description": "ID do último filme da página anterior. Omitir para primeira página."},
          {"name": "limit", "in": "query", "type": "integer", "required": false, "description": "Máximo de filmes por página (padrão: 20, máximo: 100)"}
        ],
        "responses": {
          "200": {"description": "Lista paginada de filmes", "schema": {"$ref": "#/definitions/ListMoviesResponse"}},
          "503": {"description": "Movies service indisponível", "schema": {"$ref": "#/definitions/Error"}},
          "504": {"description": "Tempo limite excedido", "schema": {"$ref": "#/definitions/Error"}}
        }
      },
      "post": {
        "summary": "Criar filme",
        "consumes": ["application/json"],
        "produces": ["application/json"],
        "parameters": [
          {"name": "X-Request-ID", "in": "header", "type": "string", "required": false, "description": "ID de rastreamento da requisição"},
          {"name": "Idempotency-Key", "in": "header", "type": "string", "required": false, "description": "Chave de idempotência para evitar duplicatas em retentativas."},
          {"name": "body", "in": "body", "required": true, "schema": {"$ref": "#/definitions/CreateMovieRequest"}}
        ],
        "responses": {
          "201": {"description": "Filme criado com sucesso (modo síncrono)", "schema": {"$ref": "#/definitions/MovieResponse"}},
          "202": {"description": "Job de criação aceito (modo assíncrono)", "schema": {"$ref": "#/definitions/JobSubmissionResponse"}},
          "400": {"description": "Filme inválido", "schema": {"$ref": "#/definitions/Error"}},
          "409": {"description": "Filme duplicado ou conflito de idempotência", "schema": {"$ref": "#/definitions/Error"}},
          "503": {"description": "Movies service indisponível", "schema": {"$ref": "#/definitions/Error"}},
          "504": {"description": "Tempo limite excedido", "schema": {"$ref": "#/definitions/Error"}}
        }
      }
    },
	"/v1/movies/{id}": {
      "get": {
        "summary": "Obter filme por ID",
        "parameters": [
          {"name": "X-Request-ID", "in": "header", "type": "string", "required": false, "description": "ID de rastreamento da requisição"},
          {"name": "id", "in": "path", "type": "integer", "required": true, "description": "ID numérico do filme"}
        ],
        "responses": {
          "200": {"description": "Filme retornado com sucesso", "schema": {"$ref": "#/definitions/MovieResponse"}},
          "400": {"description": "ID inválido", "schema": {"$ref": "#/definitions/Error"}},
          "404": {"description": "Filme não encontrado", "schema": {"$ref": "#/definitions/Error"}},
          "503": {"description": "Movies service indisponível", "schema": {"$ref": "#/definitions/Error"}},
          "504": {"description": "Tempo limite excedido", "schema": {"$ref": "#/definitions/Error"}}
        }
      },
      "delete": {
        "summary": "Excluir filme por ID",
        "parameters": [
          {"name": "X-Request-ID", "in": "header", "type": "string", "required": false, "description": "ID de rastreamento da requisição"},
          {"name": "Idempotency-Key", "in": "header", "type": "string", "required": false, "description": "Chave de idempotência para evitar duplicatas em retentativas."},
          {"name": "id", "in": "path", "type": "integer", "required": true, "description": "ID numérico do filme"}
        ],
        "responses": {
          "202": {"description": "Job de exclusão aceito (modo assíncrono)", "schema": {"$ref": "#/definitions/JobSubmissionResponse"}},
          "204": {"description": "Filme excluído com sucesso (modo síncrono)"},
          "400": {"description": "ID inválido", "schema": {"$ref": "#/definitions/Error"}},
          "404": {"description": "Filme não encontrado", "schema": {"$ref": "#/definitions/Error"}},
          "409": {"description": "Conflito de idempotência", "schema": {"$ref": "#/definitions/Error"}},
          "503": {"description": "Movies service indisponível", "schema": {"$ref": "#/definitions/Error"}},
          "504": {"description": "Tempo limite excedido", "schema": {"$ref": "#/definitions/Error"}}
        }
      }
    },
	"/v1/jobs/{id}": {
      "get": {
        "summary": "Obter status de job assíncrono",
        "parameters": [
          {"name": "id", "in": "path", "type": "string", "required": true, "description": "ID do job (UUID)"}
        ],
        "responses": {
          "200": {"description": "Job retornado com sucesso", "schema": {"$ref": "#/definitions/JobResponse"}},
          "404": {"description": "Job não encontrado", "schema": {"$ref": "#/definitions/Error"}}
        }
      }
    }
  },
  "definitions": {
    "Movie": {
      "type": "object",
      "required": ["id", "title", "year"],
      "properties": {
        "id": {"type": "integer", "example": 999999, "description": "ID numérico do filme"},
        "title": {"type": "string", "example": "Example Movie", "description": "Título do filme"},
        "year": {"type": "string", "example": "2026", "description": "Ano de lançamento"}
      }
    },
    "MovieResponse": {
      "type": "object",
      "properties": {
        "id": {"type": "integer", "example": 8},
        "title": {"type": "string", "example": "Edison Kinetoscopic Record of a Sneeze (1894)"},
        "year": {"type": "string", "example": "1894"}
      }
    },
    "CreateMovieRequest": {
      "type": "object",
      "required": ["id", "title", "year"],
      "properties": {
        "id": {"type": "integer", "example": 999999, "description": "ID numérico do filme"},
        "title": {"type": "string", "example": "Example Movie", "description": "Título do filme"},
        "year": {"type": "string", "example": "2026", "description": "Ano de lançamento"}
      }
    },
    "ListMoviesResponse": {
      "type": "object",
      "properties": {
        "movies": {
          "type": "array",
          "items": {"$ref": "#/definitions/MovieResponse"},
          "description": "Lista de filmes da página atual"
        },
        "next_cursor": {
          "type": "integer",
          "example": 28,
          "description": "Cursor para a próxima página. 0 indica que não há mais páginas."
        }
      }
    },
    "Job": {
      "type": "object",
      "properties": {
        "id": {"type": "string", "example": "uuid", "description": "ID do job (UUID)"},
        "type": {"type": "string", "example": "create_movie", "description": "Tipo do job"},
        "status": {"type": "string", "example": "pending", "description": "Status atual (pending, processing, completed, failed)"},
        "attempts": {"type": "integer", "example": 0, "description": "Número de tentativas de execução"},
        "last_error": {"type": "string", "example": "", "description": "Mensagem do último erro, se houver"}
      }
    },
    "JobResponse": {
      "type": "object",
      "properties": {
        "job": {"$ref": "#/definitions/Job"}
      }
    },
    "JobSubmissionResponse": {
      "type": "object",
      "properties": {
        "job_id": {"type": "string", "example": "uuid", "description": "ID do job criado"},
        "status": {"type": "string", "example": "pending", "description": "Status inicial do job"}
      }
    },
    "IndexResponse": {
      "type": "object",
      "properties": {
        "service": {"type": "string", "example": "sipub-tech-movies"},
        "version": {"type": "string", "example": "1.0.0"},
        "swagger": {"type": "string", "example": "/swagger/index.html"}
      }
    },
    "HealthResponse": {
      "type": "object",
      "properties": {
        "status": {"type": "string", "example": "ok"}
      }
    },
    "ReadyResponse": {
      "type": "object",
      "properties": {
        "ready": {"type": "boolean", "example": true}
      }
    },
    "Error": {
      "type": "object",
      "properties": {
        "error": {"type": "string", "example": "movie not found", "description": "Mensagem de erro"}
      }
    }
  }
}`

var SwaggerInfo = &swag.Spec{
	Version:          "1.0.0",
	Host:             "",
	BasePath:         "/",
	Schemes:          []string{"http"},
	Title:            "Sipub Tech Movies API",
	Description:      "API REST do Sipub Tech Movies — catálogo de filmes com suporte a operações síncronas e assíncronas.",
	InfoInstanceName: "swagger",
	SwaggerTemplate:  docTemplate,
}

func init() {
	swag.Register(SwaggerInfo.InstanceName(), SwaggerInfo)
}
