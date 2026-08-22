# Релиз на VDS с Ubuntu

Инструкция для сценария «сервер в интернете, игроки заходят с телефонов через
WiFi или мобильную связь». Проверено на Ubuntu 22.04 и 24.04.

Схема простая: Caddy терминирует HTTPS и проксирует на `partymaker`, который
слушает только локальный адрес. Никакой базы, никаких очередей — один процесс
и папка с распакованными паками.

## Что понадобится

- VDS с Ubuntu, 1 ГБ памяти хватает с запасом; узкое место — диск, см. «Сколько
	ресурсов»
- Домен, `A`-запись которого указывает на адрес VDS. **Без домена не обойтись:**
	телефоны ходят по HTTPS, а сертификат на голый IP не выпустить
- Порты 80 и 443 открыты наружу

## 1. Собрать релиз у себя

Фронт собирается первым — Go вшивает готовый `dist`. Затем кросс-компиляция под
Linux: cgo не используется, тулчейн не нужен, на выходе статический бинарник,
которому на сервере не нужно вообще ничего.

Windows, PowerShell:

```powershell
cd web; npm ci; npm run build; cd ..
$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o partymaker ./cmd/partymaker; Remove-Item Env:GOOS, Env:GOARCH
```

Linux или macOS:

```bash
cd web && npm ci && npm run build && cd ..
GOOS=linux GOARCH=amd64 go build -o partymaker ./cmd/partymaker
```

Проверить, что собралось то, что нужно:

```bash
file partymaker
```

Должно быть `ELF 64-bit LSB executable, x86-64, statically linked`.

## 2. Подготовить сервер

Отдельный пользователь без домашней папки и без входа в систему:

```bash
sudo useradd --system --no-create-home --shell /usr/sbin/nologin partymaker
sudo mkdir -p /var/lib/partymaker
sudo chown partymaker:partymaker /var/lib/partymaker
```

## 3. Залить бинарник

Со своей машины:

```bash
scp partymaker root@ВАШ_АДРЕС:/tmp/partymaker
```

На сервере:

```bash
sudo install -m 0755 -o root -g root /tmp/partymaker /usr/local/bin/partymaker
```

## 4. Служба systemd

`/etc/systemd/system/partymaker.service`:

```ini
[Unit]
Description=party maker
After=network-online.target
Wants=network-online.target

[Service]
User=partymaker
Group=partymaker
ExecStart=/usr/local/bin/partymaker \
  -addr 127.0.0.1:8080 \
  -data /var/lib/partymaker \
  -base-url https://party.example.com \
  -trust-proxy \
  -max-pack 300 \
  -max-rooms 50
Restart=on-failure
RestartSec=2

# Комнат может быть много, а в каждой десяток сокетов.
LimitNOFILE=65535

NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
ReadWritePaths=/var/lib/partymaker

[Install]
WantedBy=multi-user.target
```

Что здесь важно:

- **`-addr 127.0.0.1:8080`** — наружу порт не смотрит вовсе, снаружи доступен
	только Caddy
- **`-base-url`** — ваш настоящий адрес. Без него в QR-коде окажется то, что
	пришло в заголовке `Host`, и телефоны могут не найти комнату
- **`-trust-proxy`** — за прокси все запросы приходят с `127.0.0.1`, и без
	этого флага ограничение частоты сложило бы весь мир в одну корзину.
	Включать **только** за своим прокси: заголовок подделывается
- **`-max-pack`** и **`-max-rooms`** — защита диска, см. «Сколько ресурсов»

Запустить:

```bash
sudo systemctl daemon-reload && sudo systemctl enable --now partymaker
```

## 5. Caddy и HTTPS

```bash
sudo apt install -y debian-keyring debian-archive-keyring apt-transport-https curl
```

```bash
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/gpg.key' | sudo gpg --dearmor -o /usr/share/keyrings/caddy-stable-archive-keyring.gpg
```

```bash
curl -1sLf 'https://dl.cloudsmith.io/public/caddy/stable/debian.deb.txt' | sudo tee /etc/apt/sources.list.d/caddy-stable.list
```

```bash
sudo apt update && sudo apt install -y caddy
```

`/etc/caddy/Caddyfile` целиком:

```caddyfile
party.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

Этого достаточно. Caddy сам получит сертификат Let's Encrypt, сам будет его
продлевать, сам корректно проксирует WebSocket и проставит `X-Forwarded-For`
и `X-Forwarded-Proto` — на них опираются ограничение частоты и признак
`Secure` у cookie.

Сжатие не включаю намеренно: медиа из паков уже сжато, а фронт весит 83 КБ —
экономить нечего, а процессорное время тратилось бы на каждый мегабайт видео.

```bash
sudo systemctl reload caddy
```

Если поставите `request_body max_size`, значение должно быть **не меньше**
`-max-pack`, иначе Caddy отрежет загрузку раньше сервера и человек увидит
непонятную ошибку.

## 6. Файрвол

```bash
sudo ufw allow OpenSSH && sudo ufw allow 80/tcp && sudo ufw allow 443/tcp && sudo ufw enable
```

Порт 8080 открывать не нужно: он слушает только петлевой адрес.

## 7. Проверка

```bash
curl -sI https://party.example.com/ | head -1
```

Должен ответить `HTTP/2 200`. Дальше — открыть адрес в браузере, создать
комнату, загрузить пак и зайти с телефона по QR.

Логи:

```bash
sudo journalctl -u partymaker -f
```

При старте в логе видно параметры запуска: адрес, папку данных, лимиты
и признак доверия прокси. Если что-то настроено не так, это видно сразу.

## Обновление

Рестарт убивает все идущие партии — состояние живёт в памяти процесса.
Обновляйте, когда никто не играет.

```bash
scp partymaker root@ВАШ_АДРЕС:/tmp/partymaker
```

```bash
sudo systemctl stop partymaker && sudo install -m 0755 /tmp/partymaker /usr/local/bin/partymaker && sudo systemctl start partymaker
```

Папки от прерванных партий подметает сам сервер при следующем запуске —
специально чистить `/var/lib/partymaker` не нужно.

## Сколько ресурсов

**Память.** Бинарник около 10 МБ, состояние комнаты — единицы килобайт.
Гигабайта хватает с большим запасом.

**Диск — вот это узкое место.** Каждая комната распаковывает свой пак и держит
его на диске всю партию. Считать так:

```
диск ≈ max-rooms × средний размер пака
```

Плюс во время импорта пик примерно вдвое больше размера пака: рядом лежат
исходный `.siq` и уже распакованное медиа.

Отсюда `-max-rooms 50` в примере: при паке в 300 МБ это худшие 15 ГБ, что
влезает в типичный VDS. Если диск 20 ГБ, а паки у вас по 100 МБ — можно
поднять до сотни. Ставить `-max-rooms 200` при `-max-pack 300` без 60 ГБ
свободного места нельзя.

Смотреть занятое:

```bash
df -h /var/lib/partymaker
```

**Канал.** Медиа скачивает только экран, телефонам оно не отдаётся вовсе.
Зато экран тянет каждый файл в момент открытия вопроса, без предзагрузки:
на слабом канале первое видео подвиснет на секунду-другую.

Загрузка пака идёт с аплинка того, кто создаёт комнату: 88 МБ при 10 Мбит —
больше минуты. Прогресс на экране показывается, но докачки при обрыве нет.

## О чём помнить

**Комната живёт, пока жива вкладка экрана.** Ноутбук у телевизора заснул
дольше чем на минуту — партия закрыта. Это осознанное решение, см.
[product.md](product.md).

**Рестарт сервера убивает все партии.** Персистентности нет и не планируется:
`Restart=on-failure` поднимет упавший процесс, но игры не вернёт.

**Честность кнопки на смешанных сетях.** Побеждает тот, чей `buzz` первым
дошёл до сервера. Пока все играют с одного домашнего WiFi, разница в задержке
мала и всё честно. Если часть гостей сидит на мобильном интернете, у них
систематически хуже на десятки миллисекунд — больше, чем разница в реакции
людей. Место под калибровку заложено (поле `clientTs` в протоколе, флаг
`calibration` в настройках комнаты), но она не реализована — см.
[tech.md](tech.md).
