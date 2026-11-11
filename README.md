<p align="center">
  <img src="assets/main-full-logo.png" alt="hattical" width="400" />
</p>

# hattical

приложение на go; проект находится на начальном этапе разработки.

## требования

- Go 1.26.10 или новее.

## запуск

из корня проекта:

```sh
go run ./cmd/hattical
```

## сборка

```sh
go build -o bin/hattical ./cmd/hattical
./bin/hattical
```

## структура проекта

```text
assets/           Логотип и другие ресурсы
cmd/hattical/     Точка входа CLI
internal/config/  Пакет конфигурации (заготовка)
```
