# Swagger

В этой директории находятся сгенерированные файлы Swagger:

- `docs.go` — спецификация, встроенная в Go-приложение;
- `swagger.json` — OpenAPI 2.0 в формате JSON;
- `swagger.yaml` — OpenAPI 2.0 в формате YAML.

Swagger UI доступен после запуска приложения:

```text
http://localhost:8080/swagger/index.html
```

JSON-спецификация:

```text
http://localhost:8080/swagger/doc.json
```

## Генерация

Аннотации находятся в `cmd/api/main.go` и HTTP-обработчиках. После их изменения
выполните:

```bash
go install github.com/swaggo/swag/cmd/swag@v1.16.6
swag init -g cmd/api/main.go -o docs
```

Сгенерированные файлы нужно коммитить в репозиторий.
