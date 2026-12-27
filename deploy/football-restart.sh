#!/bin/sh
# Root-owned helper; no application code runs here. Do not open /opt to www.
set -eu
[ "$#" -eq 0 ] || exit 2
[ -L /srv/football-web/live/current ] || exit 3
[ "$(/usr/bin/systemctl show --value -p User football.service)" = 'football' ] || exit 4
[ "$(/usr/bin/systemctl show --value -p WorkingDirectory football.service)" = '/srv/football-web/live/current' ] || exit 5
exec /usr/bin/systemctl restart football.service
