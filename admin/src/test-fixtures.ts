import type { PlayerRecord, PositionOption } from './types'
export const testPositions: PositionOption[] = [
  { group: '前场', name: '前锋', code: 'CF' }, { group: '前场', name: '左边锋', code: 'LW' },
  { group: '前场', name: '右边锋', code: 'RW' }, { group: '中场', name: '前腰', code: 'CAM' },
]
export function testPlayer(id = 9001): PlayerRecord {
  return { id, player_id: 900, code: 'admin-test', name: '测试球员', quality: 5, positions: ['CF', 'LW', 'RW'], rating: 100, level: 30, country: '中国', club: '测试队', base_stats: [120, 80, 100, 110, 30], skill: '测试射门', skill_level: 7, legacy_position: 'FW', position_names: ['前锋', '左边锋', '右边锋'], position_abbreviation: 'CF / LW / RW', deletable: true, delete_reason: '',
    attribute_source: 'edited', base_attributes: { speed: 160, shooting: 120, free_kick: 80, aggression: 80, interference: 80, tackling: 80, ball_control: 100, passing: 100, awareness: 100, control: 110, stamina: 110, strength: 110, reaction: 30, positioning: 30, handling: 30 },
    source_id: '', skill_status: 'described', preview_key: '', birthday: '1990-01-02', birthday_note: '原文', bio: '简介', portrait_file: 'test.png', portrait_default: true, skill_description: '射门说明' }
}
