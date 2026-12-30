#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")"

if (( EUID != 0 )); then
    echo 'Запустите sudo bash install.sh' >&2
    exit 1
fi

# На 64-битном ядре может работать 32-битная Raspberry Pi OS.
case "$(dpkg --print-architecture)" in
    arm64) binary=partymaker-arm64 ;;
    armhf) binary=partymaker-arm ;;
    *) echo 'Нужна Raspberry Pi OS arm64 или armhf.' >&2; exit 1 ;;
esac
test -s "$binary" && test -s partymaker-openrouter.service || {
    echo 'Распакуйте архив релиза целиком.' >&2
    exit 1
}

config=/etc/partymaker-openrouter.env
if [[ ! -s $config || ${1:-} == --new-key ]]; then
    read -r -s -p 'OpenRouter API key: ' key
    printf '\n'
    if [[ ! $key =~ ^[a-zA-Z0-9._-]+$ ]]; then
        echo 'Введите только ключ OpenRouter, без кавычек и префикса Bearer.' >&2
        exit 1
    fi
    tmp=$(mktemp "$config.XXXXXX")
    trap 'rm -f -- "$tmp"' EXIT
    printf 'OPENROUTER_API_KEY=%s\n' "$key" > "$tmp"
    unset key
    mv -f -- "$tmp" "$config"
    trap - EXIT
fi
chmod 0600 "$config"

install -m 0755 "$binary" /usr/local/bin/partymaker-openrouter
install -m 0644 partymaker-openrouter.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable partymaker-openrouter
systemctl restart partymaker-openrouter
sleep 1
systemctl is-active --quiet partymaker-openrouter || {
    echo 'Ошибка запуска. Проверьте sudo journalctl -u partymaker-openrouter -n 30' >&2
    exit 1
}
echo 'Party Maker запущен. Добавьте в Caddyfile блок для своего поддомена:'
echo 'party.example.com {'
echo '    reverse_proxy 127.0.0.1:8080'
echo '}'
