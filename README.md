# Поток

Поток (DARTS) ведёт заказы сервисного центра. Мастер работает в окне на компьютере: создаёт заказ, двигает статус, отвечает в чате и настраивает название, цвет, знак и адрес. Клиент открывает сайт и смотрит свой ремонт по телефону или по номеру заказа.

Сервер один, на Go. Данные лежат в Postgres. Картинки — в папке `data/uploads`. Сайт клиента этот же сервер отдаёт сам, поэтому страница и запросы идут с одного адреса.

## Что нужно

- Go 1.22
- Node.js 22
- PostgreSQL 16
- для окна мастера: gcc, GTK 3 и WebKit2GTK 4.1, [Wails 2](https://wails.io)

База для локальной работы:

```sql
CREATE USER darts WITH PASSWORD 'darts';
CREATE DATABASE darts OWNER darts;
```

## Сайт и API

```bash
cd site && npm install && npm run build && cd ..
go run ./cmd/api
```

Сайт открывается на http://127.0.0.1:8741

Ключ мастерской создаётся при первом запуске и лежит в `data/shop.key`. Им пользуются запросы окна мастера. На сайт клиента ключ не попадает. Свой ключ можно задать переменной `SHOP_KEY`.

## Окно мастера

Запускайте его вместо `go run ./cmd/api`: окно само поднимает тот же сервер на порту 8741.

```bash
cd desktop/frontend && npm install && npm run build && cd ..
go install github.com/wailsapp/wails/v2/cmd/wails@v2.10.2
wails build
./build/bin/potok
```

Во время разработки интерфейса: `wails dev` из папки `desktop`.
