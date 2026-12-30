# Party Maker на Raspberry Pi с Caddy

Архив `release/party-maker-pi.tar.gz` содержит игру со встроенным интерфейсом
для Raspberry Pi OS arm64 и armhf, установщик и службу systemd. На Pi нужны
работающий Caddy на том же хосте, свободный порт 8080 и доступ к OpenRouter.
Go, Node.js, Python и модели для озвучки на Pi устанавливать не нужно.

## Установка

Скопируйте готовый архив из корня проекта, подставив свои имя и адрес Pi.
Если вы собираете релиз из исходников, сначала выполните
`./deploy/raspberry-pi/build.ps1` в PowerShell на Windows.

```powershell
scp .\release\party-maker-pi.tar.gz pi@raspberrypi.local:~/
ssh pi@raspberrypi.local
```

На Pi выполните команды ниже. При первом запуске вставьте ключ OpenRouter
в скрытое поле и нажмите Enter. Служба запускается сразу и после перезагрузки.

```bash
tar -xzf ~/party-maker-pi.tar.gz -C ~
cd ~/party-maker-pi
sudo bash install.sh
```

Ключ хранится в `/etc/partymaker-openrouter.env` с правами `0600` для root.
Он не попадает в архив и командную строку. Для смены ключа выполните
`sudo bash install.sh --new-key` из каталога распакованного релиза.

## Прокси только для OpenRouter

Если на Pi работает Xray с HTTP-входом на `127.0.0.1:10809`, проверьте его
без ключа. Ожидается HTTP 200.

```bash
curl --noproxy '' --proxy http://127.0.0.1:10809 --max-time 15 -sS -o /dev/null -w '%{http_code}\n' https://openrouter.ai/api/v1/models
```

Для службы добавьте через `sudo systemctl edit partymaker-openrouter` строки

```ini
[Service]
Environment=PM_OPENROUTER_PROXY=http://127.0.0.1:10809
```

Перезапустите службу между партиями командой
`sudo systemctl restart partymaker-openrouter`. Для SOCKS5 используйте
`socks5h://127.0.0.1:10808`, если это адрес вашего входа.
Прокси применяется только к HTTPS-запросам проверки ответов на
`openrouter.ai`. При недоступности прокси прямого повтора нет.
Подключения игроков, WebSocket, загрузки и медиа идут через Caddy как обычно.

## Поддомен

Направьте DNS поддомена на ваш сервер. В действующий `/etc/caddy/Caddyfile`
добавьте отдельный блок, заменив `party.example.com` своим поддоменом.

```caddyfile
party.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

Caddy передаёт WebSocket, исходный Host и схему HTTPS. Из них игра собирает
ссылку для QR. Порт 8080 доступен только на самой Pi.

**На публичном поддомене любой посетитель сможет создать комнату, загрузить
пак и расходовать баланс OpenRouter.** Для игры с друзьями используйте отдельный
ключ с лимитом расходов. Чтобы ограничить создание комнат паролем, выполните
`caddy hash-password` и добавьте внутрь блока сайта перед `reverse_proxy`
эти строки с полученным хешем (Caddy 2.8+).

```caddyfile
@create path /api/rooms
basic_auth @create {
    owner ВСТАВЬТЕ_ХЕШ
}
```

Пароль потребуется на экране при создании комнаты. Игроки входят по QR без него.
Проверьте конфигурацию и примените её.

```bash
sudo caddy validate --config /etc/caddy/Caddyfile && sudo systemctl reload caddy
curl -I https://party.example.com/
```

Откройте поддомен, создайте комнату без ведущего и проверьте вход с телефона.
Для проверки модели отправьте ответ, отличный от эталона. Запуск службы сам
по себе не проверяет ключ. В журнале ищите `provider=openrouter`,
`model=openai/gpt-4o-mini` и `http_status=200`. Журнал содержит тексты вопросов,
эталоны и ответы игроков.

```bash
sudo systemctl status partymaker-openrouter
sudo journalctl -u partymaker-openrouter -f
```

## Обновление

Повторите установку с новым архивом между партиями. Установщик сохраняет ключ
и перезапускает службу, при этом текущие комнаты закрываются. Служба допускает
до пяти комнат одновременно и паки до 300 МиБ. Оставьте место для распаковки
медиа в `/var/lib/partymaker-openrouter`.
