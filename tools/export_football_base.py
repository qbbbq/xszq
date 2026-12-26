"""只导出首服配置。用 mysql 批处理模式导入已执行 -migrate 的全新 MySQL 8 库，禁止 --force。"""
from pathlib import Path
import gzip
import hashlib
import sqlite3
import sys

TABLES = {
    'versions': 'id player_id code quality name position tombstoned',
    'version_profiles': 'version_id positions rating level country club base_stats skill skill_level birthday birthday_note bio portrait_file portrait_default skill_description',
    'version_attributes': 'version_id attributes source',
    'player_import_sources': 'external_id source version_id',
    'portraits': 'file data source author license',
    'portrait_pairs': 'id original card version_id active',
    'skill_overrides': 'version_id revision data',
    'formations': 'id name shape enabled description',
    'formation_slots': 'formation_id slot_id zone label y allowed_positions place',
    'formation_bonus': 'formation_id scope stat percent',
    'formation_counters': 'formation_id target_formation_id scope stat percent',
    'formation_sequences': 'key sequence',
    'album_configs': 'id revision data',
    'quest_configs': 'id revision tasks draw',
    'bench_rules': 'id initial step price maximum revision',
    'exchange_rules': 'id min_price max_price max_listings hours fee_bps',
    'item_permissions': 'item tradable',
    'draw_pools': 'pool revision config members',
}


def literal(value):
    if value is None:
        return 'NULL'
    if isinstance(value, str):
        return "CONVERT(X'" + value.encode().hex() + "' USING utf8mb4)"
    if isinstance(value, bytes):
        return "X'" + value.hex() + "'"
    if isinstance(value, (float, int)):
        return str(value)
    raise ValueError('未知配置类型')


def generate(db):
    db.execute('BEGIN')
    if db.execute('pragma integrity_check').fetchall() != [('ok',)]:
        raise ValueError('源库完整性检查失败')
    yield 'SET NAMES utf8mb4;'
    yield 'CREATE TEMPORARY TABLE bootstrap_checks (ok INT NOT NULL CHECK (ok=1));'
    yield 'START TRANSACTION;'
    yield "INSERT INTO bootstrap_checks SELECT DATABASE()='football_prod' AND NOT EXISTS(SELECT 1 FROM game_accounts) AND NOT EXISTS(SELECT 1 FROM game_cards) AND NOT EXISTS(SELECT 1 FROM game_players) AND NOT EXISTS(SELECT 1 FROM game_sessions) AND NOT EXISTS(SELECT 1 FROM game_wallet_entries) AND NOT EXISTS(SELECT 1 FROM game_player_import_sources);"
    # 仅替换全新库的预置配置，不复制迁移标记、玩家导入批次、库存、活动进度或流水。
    for key in reversed(TABLES):
        yield f'DELETE FROM `game_{key}`;'
    for key, fields in TABLES.items():
        cols = ','.join('`'+x+'`' for x in fields.split())
        rows = db.execute(f'SELECT {cols} FROM game_{key}').fetchall()
        print(key, len(rows))
        for row in rows:
            yield f'INSERT INTO `game_{key}` ({cols}) VALUES (' + ','.join(map(literal, row)) + ');'
        yield f'INSERT INTO bootstrap_checks SELECT COUNT(*)={len(rows)} FROM game_{key};'
    for (config,) in db.execute('SELECT config FROM game_shop_state WHERE id=1'):
        yield f'UPDATE game_shop_state SET config={literal(config)} WHERE id=1;'
    # initializeItems 只预置 101/102。旧版 1～9 已下架；保护膜和体力水由 ensureShopSupplies 首次访问时创建。
    for kind, item, price, enabled in db.execute("SELECT kind,item,unit_price,enabled FROM game_shop_products WHERE batch_id=0 AND kind IN ('drink','item')"):
        if kind == 'item' and item in range(1, 10) and not enabled:
            continue
        if (kind,item,price,enabled) in [('drink',0,10,1),('item',106,50,1)]:
            continue
        if kind != 'item' or item not in (101,102):
            raise ValueError('存在未支持的非默认常驻商品，需要人工核对')
        condition = f'batch_id=0 AND CAST(kind AS BINARY)={literal(kind)} AND item={literal(item)}'
        yield f'INSERT INTO bootstrap_checks SELECT COUNT(*)=1 FROM game_shop_products WHERE {condition};'
        yield f'UPDATE game_shop_products SET unit_price={literal(price)},enabled={literal(enabled)} WHERE {condition};'
    yield 'INSERT INTO bootstrap_checks SELECT COUNT(*)=0 FROM game_source_bindings b LEFT JOIN game_versions v ON b.version_id=v.id WHERE v.id IS NULL OR v.tombstoned<>b.tombstoned;'
    yield 'INSERT INTO bootstrap_checks SELECT COUNT(*)=0 FROM game_formations f WHERE (SELECT COUNT(*) FROM game_formation_slots s WHERE s.formation_id=f.id)<>7;'
    yield 'COMMIT;'


if __name__ == '__main__':
    source, target = map(Path, sys.argv[1:])
    with sqlite3.connect(source.resolve().as_uri()+'?mode=ro', uri=True) as db:
        payload = ('\n'.join(generate(db))+'\n').encode()
    packed = gzip.compress(payload, mtime=0)
    with target.open('xb') as out:
        out.write(packed)
    print(len(packed), hashlib.sha256(packed).hexdigest())
