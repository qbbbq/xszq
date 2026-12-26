#!/bin/bash
set -euo pipefail
umask 077
cd /opt/football/config
[[ $EUID == 0 && ! -e football.env && -S /tmp/mysql.sock ]] || exit 1
read -r -s -p 'football_app MySQL password: ' password
printf '\n'
[[ $password =~ ^[a-zA-Z0-9]{20,80}$ ]] || { echo 'Invalid format'; exit 1; }
tmp=$(mktemp .mysql.XXXXXXXX)
trap 'rm -f -- "$tmp"' EXIT
printf '[client]\nuser=football_app\npassword=%s\nsocket=/tmp/mysql.sock\n' "$password" > "$tmp"
tables=$(mysql --defaults-file="$tmp" --protocol=socket --batch --skip-column-names football_prod -e 'SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()')
[[ $tables == 0 ]] || { echo 'Database is not empty'; exit 1; }
set -C
printf 'DB_HOST=unix:/tmp/mysql.sock\nDB_NAME=football_prod\nDB_USER=football_app\nDB_PASSWORD=%s\nCLUB_PORT=28186\nADMIN_WEB_DIR=/opt/football/current/admin\n' "$password" > football.env
unset password
echo DB_READY
