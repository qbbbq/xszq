package game

import (
	"fmt"
	"time"
)

func defaultAlbumConfig() AlbumConfig {
	c := AlbumConfig{Revision: 1, FixedCap: 50, PercentCap: 20}
	vouchers := func(amount int) AlbumReward {
		return AlbumReward{Kind: "vouchers", Amount: int64(amount)}
	}
	for _, q := range []struct {
		key, name               string
		quality, first, maximum int
	}{
		{"orange", "橙卡", 3, 10, 70},
		{"veteran", "元老卡", 4, 15, 40},
	} {
		c.Rules = append(c.Rules, AlbumRule{
			Key: "first_" + q.key, Name: q.name + "首藏", Kind: "first", Enabled: true, Quality: q.quality, Count: 1,
			Rewards: []AlbumReward{vouchers(q.first), {Kind: "random_item", Amount: 1, ItemIDs: []uint64{NormalItem, ExperienceItem, StoneItem}}},
		})
		// The initial published pools contain 75 orange and 47 veteran versions.
		for _, n := range []int{1, 3, 5, 10, 15, 20, 30, 40, 50, 60, 70} {
			if n > q.maximum {
				break
			}
			c.Rules = append(c.Rules, AlbumRule{
				Key: fmt.Sprintf("milestone_%s_%d", q.key, n), Name: fmt.Sprintf("%s收藏 %d 种", q.name, n),
				Kind: "milestone", Enabled: true, Quality: q.quality, Count: n, Rewards: []AlbumReward{vouchers(10 * n)},
			})
		}
	}
	for i, n := range []int{1, 2, 4, 7, 12} {
		c.Rules = append(c.Rules, AlbumRule{
			Key: fmt.Sprintf("star_%d", i+1), Name: fmt.Sprintf("收藏 %d 星", i+1), Kind: "star", Enabled: true,
			Count: n, Rewards: []AlbumReward{{Kind: "item", ID: ExperienceItem, Amount: int64(i + 1)}},
		})
	}
	start := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.FixedZone("CST", 8*3600))
	c.Rules = append(c.Rules,
		AlbumRule{Key: "title_collector", Name: "球星收藏家", Kind: "title", Enabled: true, Count: 10},
		AlbumRule{Key: "event_202701", Name: "新年集卡周", Kind: "event", Count: 5, Start: start.Unix(), End: start.AddDate(0, 0, 7).Unix(), Rewards: []AlbumReward{vouchers(50)}},
	)

	for _, preset := range []struct {
		key, name string
		members   []uint64
		main, sub string
	}{
		{"duo", "绝代双骄", []uint64{103, drawCR}, "attack", "organization"},
		{"msn", "MSN", []uint64{103, 1000616, 1000150}, "attack", "organization"},
		{"bbc", "BBC", []uint64{1000686, 1000435, drawCR}, "attack", "body"},
		{"robbery", "罗贝里", []uint64{1000586, 1000733}, "speed", "ball_control"},
		{"brazil_artists", "巴西艺术家", []uint64{1000592, 1000188, 1000150}, "ball_control", "free_kick"},
		{"xib", "哈白布", []uint64{1000231, 1000111, 1000329}, "organization", "passing"},
		{"midfield_grinders", "中场绞肉机", []uint64{202, 203}, "defense", "body"},
		{"galaxy_artists", "银河艺术家", []uint64{1000653, 208}, "organization", "awareness"},
		{"iron_wall", "钢铁防线", []uint64{1000145, 1000407}, "defense", "tackling"},
		{"captains", "铁血队长", []uint64{1000400, 1000428, 1000500}, "defense", "body"},
		{"german_keepers", "德国门神", []uint64{1000196, 1000650}, "goalkeeping", "reaction"},
		{"century_keepers", "世纪门神", []uint64{1000324, 1000211, 1000196}, "goalkeeping", "positioning"},
	} {
		b := AlbumBond{Key: preset.key, Name: preset.name, Members: preset.members}
		levels := [5][3]int{{1, 2, 0}, {3, 5, 0}, {5, 8, 3}, {10, 12, 5}, {20, 18, 8}}
		if b.Key == "duo" {
			levels = [5][3]int{{1, 3, 3}, {2, 5, 5}, {3, 5, 5}, {5, 5, 5}, {10, 5, 5}}
		}
		for _, level := range levels {
			tier := AlbumTier{Count: level[0], Rewards: []AlbumReward{vouchers(10 * level[0])}}
			tier.Bonuses = []AlbumBonus{{Stat: preset.main, Scope: "all", Fixed: level[1]}}
			if level[2] != 0 {
				tier.Bonuses = append(tier.Bonuses, AlbumBonus{Stat: preset.sub, Scope: "all", Fixed: level[2]})
			}
			b.Tiers = append(b.Tiers, tier)
		}
		if b.Key == "duo" {
			b.Tiers[2].Skills = []AlbumSkill{{Kind: "genius", Name: "天才领域", Target: 103, Chance: 2500, Percent: 15, Duration: 30, Cooldown: 300, Limit: 3}}
			b.Tiers[3].Skills = []AlbumSkill{{Kind: "king", Name: "王者之心", Target: drawCR, Chance: 2500, Percent: 15, Duration: 30, Cooldown: 300, Limit: 3}}
			b.Tiers[4].Skills = []AlbumSkill{{Kind: "duo", Name: "双骄时代", Target: 103, Partner: drawCR, Chance: 5000, Percent: 10, Duration: 60, Cooldown: 300, Limit: 3}}
		}
		c.Bonds = append(c.Bonds, b)
	}
	return albumConfigArrays(c)
}
