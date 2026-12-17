# netbox-go-client

Автономный CLI-инструмент на Go (только стандартная библиотека, без внешних зависимостей) для идемпотентного наполнения и синхронизации **NetBox 4.7+** через REST API.

## Основные возможности

- **Работа с NetBox 4.7 API:** поддержка `v2`-токенов (`Authorization: Bearer nbt_...`), обход самоподписанных TLS-сертификатов и автоматическая пагинация (`FetchAll[T]`).
- **Генерация имён по Стандарту v2.2:** автоматическое построение кодов узлов из русских адресов (`Болдина, 29` → `bldn29`, `Ханинский проезд, 6` → `hanpr6`) и валидация целевых имён устройств (`tul-bldn29-csw01`) по регулярному выражению.
- **Устойчивый импорт из CSV:** поиск колонок по именам заголовков (независимо от их порядка в Excel), очистка `UTF-8 BOM`, сквозная нумерация однотипных устройств на одном узле (`01, 02, 03...`) и поддержка внешних исключений (`--overrides`).
- **Безопасность и идемпотентность:** режим предварительной проверки (`--dry-run`) и аккуратный `PATCH` только изменённых полей без потери ручных правок.

## Структура проекта

```text
netbox-go-client/
├── cmd/
│   ├── bootstrap/        # Разовая инициализация ролей, платформ и Custom Fields
│   └── import-devices/   # Универсальный импортёр площадок, устройств и Management IP из CSV
├── internal/
│   ├── config/           # Загрузка параметров подключения из .env
│   ├── naming/           # Транслитерация, генерация кодов узлов и валидация hostname
│   └── netbox/           # Клиент REST API 4.7 (client.go, types.go, ensure.go, fetch.go)
├── data/                 # Рабочие CSV-выгрузки и overrides.json
├── bin/                  # Скомпилированные бинарные файлы
└── .env                  # Конфигурация и токен API (не коммитится в Git)
```

## Быстрый старт

### 1. Настройка окружения

Создайте файл `.env` в корне проекта:

```ini
NETBOX_URL=https://10.135.249.43
NETBOX_TOKEN=nbt_ваш_ключ.ваш_секрет
INSECURE_TLS=true
```

### 2. Сборка утилит

```bash
go test ./...
go build -o bin/bootstrap ./cmd/bootstrap
go build -o bin/import-devices ./cmd/import-devices
```

### 3. Первичная инициализация справочников

Создаёт роли устройств (`csw`, `agg`, `asw`, `bras` и др.), платформы и кастомные поля (`cli_hostname`, `connection_protocol`):

```bash
./bin/bootstrap
```

### 4. Импорт оборудования из CSV

Перед боевой загрузкой всегда проверяйте результат через `--dry-run`:

```bash
# Предпросмотр без записи в NetBox
./bin/import-devices --file data/core.csv --dry-run

# Боевая загрузка с дополнительным словарём сокращений улиц
./bin/import-devices --file data/core.csv --overrides data/overrides.json
```

## Формат входного CSV

Разделитель колонок — точка с запятой (`;`), кодировка — `UTF-8`. Порядок столбцов произвольный, лишние столбцы из Excel игнорируются.

**Обязательные колонки:**
`cli_hostname;region_slug;region_prefix;street;house;ip;device_type_slug;role_slug;platform_slug;protocol`

**Пример строки:**

```csv
cli_hostname;region_slug;region_prefix;street;house;ip;device_type_slug;role_slug;platform_slug;protocol
jb29;tula;tul;Болдина;29;172.23.193.117;juniper-ex4600-40f;core-switch;junos;netconf
```
