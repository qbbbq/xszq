"""Read-only checks of the expected migration and preserved application data."""
import json
from pathlib import Path
import sqlite3
import sys

def open_ro(name):
    return sqlite3.connect(Path(name).resolve().as_uri() + '?mode=ro', uri=True)

old, new = map(open_ro, sys.argv[1:3])
if len(sys.argv) == 4:
    trial = open_ro(sys.argv[3])
    query = "select name from sqlite_master where type='table' and name like 'game_%' order by name"
    tables = new.execute(query).fetchall()
    if tables != trial.execute(query).fetchall():
        raise ValueError('trial table list differs')
    for (table,) in tables:
        if not table.replace('_','').isalnum():
            raise ValueError('unexpected table name')
        sql = f'SELECT * FROM "{table}" ORDER BY rowid'
        if new.execute(sql).fetchall() != trial.execute(sql).fetchall():
            raise ValueError('trial rows differ: ' + table)
    print('Trial and final tables match:', len(tables))
changed = []
for db in (old, new):
    if db.execute('pragma integrity_check').fetchall() != [('ok',)]:
        raise ValueError('database integrity check failed')
    print(db.execute('select count(*) from game_versions').fetchone())
    print(db.execute('select positions from game_version_profiles where version_id=301').fetchone())
    print(db.execute("select name from sqlite_master where name like 'game_formation%' order by name").fetchall())
for (name,) in old.execute("select name from sqlite_master where type='table' and name like 'game_%' order by name"):
    if name in ('game_versions', 'game_version_profiles'):
        continue
    if not name.replace('_','').isalnum():
        raise ValueError('unexpected name')
    left, right = (db.execute(f'SELECT * FROM "{name}" ORDER BY rowid').fetchall() for db in (old,new))
    print(name, len(left), len(right), left == right)
    if name == 'game_formations':
        if len(right) != len(left) + 8:
            raise ValueError('expected exactly eight new presets')
        for ident, title, shape, enabled, description in old.execute('select id,name,shape,enabled,description from game_formations'):
            display = '-'.join(reversed(shape.split('-'))) + title.removeprefix(shape + '-')
            if new.execute('select name,shape,enabled,description from game_formations where id=?', (ident,)).fetchone() != (display,shape,enabled,description):
                raise ValueError('legacy formation changed')
    elif name == 'game_formation_slots':
        columns = 'formation_id,slot_id,zone,label,y,allowed_positions'
        original, updated = (set(db.execute(f'select {columns} from game_formation_slots')) for db in (old, new))
        if not original <= updated or len(updated) != len(original)+56 or new.execute("select count(*) from game_formation_slots where coalesce(place,'')='' ").fetchone()[0]:
            raise ValueError('unexpected formation slot changes')
    elif name == 'game_formation_sequences':
        seq = dict(new.execute('select key,sequence from game_formation_sequences'))
        if seq.get('__fixed_layout_v1__') != 1 or any(seq.get(k,-1)<v for k,v in old.execute('select key,sequence from game_formation_sequences')):
            raise ValueError('invalid formation sequence')
    elif left != right:
        changed.append(name)
if changed:
    raise SystemExit('changed tables: ' + ', '.join(changed))
if new.execute('select count(*) from game_versions').fetchone()[0] != 926 or json.loads(new.execute('select positions from game_version_profiles where version_id=301').fetchone()[0]) != ['CWP']:
    raise ValueError('unexpected catalog or role')
