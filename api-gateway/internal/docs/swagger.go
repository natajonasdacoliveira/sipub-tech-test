package docs

import "github.com/swaggo/swag"

const docTemplate = `{
  "swagger": "2.0",
  "info": {
    "description": "REST API for the Sipub Tech Movies microservices test.",
    "title": "Sipub Tech Movies API",
    "version": "1.0.0"
  },
  "host": "{{.Host}}",
  "basePath": "/",
  "schemes": ["http"],
  "paths": {
    "/": {
      "get": {
        "summary": "API index",
        "responses": {
          "200": {"description": "API route index"}
        }
      }
    },
    "/health": {
      "get": {
        "summary": "Process health",
        "responses": {
          "200": {"description": "process is alive"}
        }
      }
    },
    "/ready": {
      "get": {
        "summary": "Readiness check",
        "responses": {
          "200": {"description": "gateway can reach movies service"},
          "503": {"description": "movies service unavailable"}
        }
      }
    },
    "/movies/": {
      "get": {
        "summary": "List movies",
        "parameters": [
          {"name": "X-Request-ID", "in": "header", "type": "string", "required": false}
        ],
        "responses": {
          "200": {"description": "movies returned"},
          "503": {"description": "movies service unavailable"},
          "504": {"description": "deadline exceeded"}
        }
      },
      "post": {
        "summary": "Create movie",
        "consumes": ["application/json"],
        "produces": ["application/json"],
        "parameters": [
          {"name": "X-Request-ID", "in": "header", "type": "string", "required": false},
          {"name": "Idempotency-Key", "in": "header", "type": "string", "required": false, "description": "Recommended for externally retried POST requests."},
          {"name": "movie", "in": "body", "required": true, "schema": {"$ref": "#/definitions/Movie"}}
        ],
        "responses": {
          "202": {"description": "movie creation job accepted"},
          "201": {"description": "movie created in sync mode"},
          "400": {"description": "invalid movie"},
          "409": {"description": "duplicate movie or idempotency conflict"},
          "503": {"description": "movies service unavailable"},
          "504": {"description": "deadline exceeded"}
        }
      }
    },
    "/movies/{id}": {
      "get": {
        "summary": "Get movie by id",
        "parameters": [
          {"name": "X-Request-ID", "in": "header", "type": "string", "required": false},
          {"name": "id", "in": "path", "type": "integer", "required": true}
        ],
        "responses": {
          "200": {"description": "movie returned"},
          "400": {"description": "invalid id"},
          "404": {"description": "movie not found"},
          "503": {"description": "movies service unavailable"},
          "504": {"description": "deadline exceeded"}
        }
      },
      "delete": {
        "summary": "Delete movie by id",
        "parameters": [
          {"name": "X-Request-ID", "in": "header", "type": "string", "required": false},
          {"name": "Idempotency-Key", "in": "header", "type": "string", "required": false, "description": "Recommended for externally retried DELETE requests."},
          {"name": "id", "in": "path", "type": "integer", "required": true}
        ],
        "responses": {
          "202": {"description": "movie deletion job accepted"},
          "204": {"description": "movie deleted in sync mode"},
          "400": {"description": "invalid id"},
          "404": {"description": "movie not found"},
          "409": {"description": "idempotency conflict"},
          "503": {"description": "movies service unavailable"},
          "504": {"description": "deadline exceeded"}
        }
      }
    },
    "/jobs/{id}": {
      "get": {
        "summary": "Get internal movie job status",
        "parameters": [
          {"name": "id", "in": "path", "type": "string", "required": true}
        ],
        "responses": {
          "200": {"description": "job returned"},
          "404": {"description": "job not found"}
        }
      }
    }
  },
  "definitions": {
    "Movie": {
      "type": "object",
      "required": ["id", "title", "year"],
      "properties": {
        "id": {"type": "integer", "example": 999999},
        "title": {"type": "string", "example": "Example Movie"},
        "year": {"type": "string", "example": "2026"}
      }
    },
    "Error": {
      "type": "object",
      "properties": {"error": {"type": "string", "example": "movie not found"}}
    }
  }
}`

var SwaggerInfo = &swag.Spec{
	Version:          "1.0.0",
	Host:             "localhost:8080",
	BasePath:         "/",
	Schemes:          []string{"http"},
	Title:            "Sipub Tech Movies API",
	Description:      "REST API for the Sipub Tech Movies microservices test.",
	InfoInstanceName: "swagger",
	SwaggerTemplate:  docTemplate,
}

func init() {
	swag.Register(SwaggerInfo.InstanceName(), SwaggerInfo)
}
