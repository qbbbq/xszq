package game

import (
	"math"
	"math/rand/v2"
	"strings"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BotProfile struct {
	ID         uint64 `json:"id"`
	Manager    string `json:"manager"`
	Club       string `json:"club"`
	AvatarSeed int64  `json:"avatar_seed"`
}

type BotProfileChange struct {
	Before BotProfile `json:"before"`
	After  BotProfile `json:"after"`
}

type botNamePool map[string]bool

func botWord(words ...string) string { return words[rand.IntN(len(words))] }

func botManager() string {
	pick := botWord
	switch rand.IntN(8) {
	case 0:
		return pick("阿衡", "饼干", "东子", "大勇", "小满", "芋圆", "南瓜", "一帆", "七七", "陈皮", "麦芽", "大飞", "北北", "叮当", "木头", "老莫", "肥仔", "橘子", "薯条", "豆包", "舟舟", "阿灿", "二毛", "海盐", "柚子", "皮蛋", "乔木", "春卷", "白露", "莫问")
	case 1:
		return pick("Leo", "Milo", "Nico", "Ray", "Vincent", "Joey", "Kai", "Finn", "Kevin", "Ace", "Mike", "Toby", "Andy", "Evan", "Jay", "max", "zoe", "Dylan", "Luna", "West") + pick("", "", "", "_7", "11", "23", "99", "_L", ".K")
	case 2:
		return pick("只会左脚", "越位了吗", "门柱是我家", "看台常客", "球衣还没干", "补时绝平", "铁杆枪迷", "红黑十年", "边路有空", "传我啊", "老特拉福德的雨", "南看台散客", "后腰不背锅", "我来守门", "左路快马", "单刀别慌", "安菲尔德夜未眠", "任意球交给我", "替补也快乐", "人过球留", "半场就喘", "熬夜等欧冠", "角旗附近", "禁区散步", "中场节拍器", "草根门神", "开球叫我", "一脚踢上天")
	case 3:
		return pick("冰美式少冰", "正在等公交", "晚点回消息", "再睡五分钟", "汽水冒泡", "今天吃面", "路过买瓶水", "奶茶半糖", "老街修车铺", "隔壁桌同学", "鱼香肉丝盖饭", "手机剩一格", "出门忘带伞", "锅里有饭", "西瓜靠中间", "周末不早起", "风吹麦浪", "云朵收藏家", "耳机分你一半", "凌晨便利店", "午休中", "先遛个狗", "酸菜多加点", "雨后骑车", "巷口卖豆花", "一碗热干面", "下班打卡", "跑调大王")
	case 4:
		return pick("小周", "老杨", "小林", "阿泽", "大熊", "苏打", "小马", "小虎", "老白", "阿杰", "阿文", "老吴", "大橙子", "阿哲", "阿豪", "小夏") + pick("同学", "在路上", "不熬夜", "看球中", "踢中场", "想放假", "爱远射", "不加班", "打边锋", "慢半拍")
	case 5:
		return pick("阿南", "小鱼", "橘猫", "老陈", "可乐", "松子", "小宇", "老高", "胖达", "布丁", "小江", "山海", "流星", "小顾") + pick("7号", "10", "_88", "1998", "03", "77", "9527", "23号", "_21", "90后")
	case 6:
		return pick("小熊", "阿飞", "薄荷", "老王", "橙子", "小齐", "南风", "小鹿", "米粒", "蓝调", "阿森", "七月") + pick("Max", "_K", "Leo", "Q", "Neko", "Zzz", "Go", "Fox", "JR", "Plus")
	default:
		return pick("林", "许", "周", "顾", "沈", "陆", "江", "陈", "叶", "苏", "夏", "唐", "宋", "秦", "程", "黎") + pick("知远", "明扬", "子安", "景行", "向南", "川", "宁", "清禾", "一鸣", "然", "辰", "航", "星野", "言", "晓风")
	}
}

func botClub() string {
	pick := botWord
	switch rand.IntN(5) {
	case 0:
		return pick("夜宵摊联队", "七人行", "乌龙研究所", "不散场", "全村的希望", "快乐星期天", "加时再说", "球场钉子户", "楼下小卖部", "周末有球", "野球公园", "球鞋打滑", "下班十一人", "传球随缘", "最后一班车", "五点半开球", "烧烤摊竞技", "小区冠军", "逆风翻盘", "老友记", "街坊踢馆团", "草皮养护队", "一群老男孩", "散步也能赢")
	case 1:
		return pick("Highland", "Blue", "River", "East", "Red", "Oak", "Storm", "Silver", "North", "Ocean", "Rising", "Black") + " " + pick("United", "Stars", "Rovers", "Wolves", "City", "FC", "Athletic", "Lions", "Rangers")
	case 2:
		return pick("梧桐巷", "九号码头", "老厂区", "大学路", "解放桥", "环城西路", "三里屯", "后海", "鼓楼", "青云里", "十字街", "南门", "滨河路", "东山口") + pick("青年", "球友会", "FC", "联队", "小分队", "老伙计", "足球社", "兄弟连")
	default:
		return pick("南城", "北岸", "东港", "海州", "滨江", "青石", "西岭", "松林", "长风", "白沙", "金陵", "临海", "江湾", "鹿城", "云山", "星湖", "山城", "榕城", "河畔", "竹溪", "海滨", "石桥", "枫林", "新港") +
			pick("联队", "竞技", "青年", "流浪者", "飞鹰", "海豚", "雄狮", "星火", "风暴", "红枫", "先锋", "追风者", "蓝鲸", "闪电", "猎隼", "远征军", "飞马", "野狼", "绿茵", "晨星")
	}
}

func (used botNamePool) next(generate func() string) string {
	// Only unbounded legacy migrations need to recycle the vocabulary.
	if len(used) >= 1000 {
		clear(used)
	}
	for {
		name := generate()
		if !used[name] {
			used[name] = true
			return name
		}
	}
}

func botAvatarSeed() int32 { return 1 + rand.Int32N(math.MaxInt32) }

func botProfiles(db *gorm.DB, ids []uint64) (map[uint64]BotProfile, error) {
	if len(ids) < 1 || len(ids) > 100 {
		return nil, ErrInvalid
	}
	profiles := make(map[uint64]BotProfile, len(ids))
	for _, id := range ids {
		if !safeCatalogID(id) || profiles[id].ID != 0 {
			return nil, ErrInvalid
		}
		profiles[id] = BotProfile{ID: id}
	}
	var rows []BotProfile
	if err := db.Model(&gameAccount{}).Select("id, manager, club, avatar_seed").Where("is_bot = ? AND id IN ?", true, ids).Order("id").Find(&rows).Error; err != nil {
		return nil, errInternal
	}
	if len(rows) != len(ids) {
		return nil, ErrConflict
	}
	for _, p := range rows {
		profiles[p.ID] = p
	}
	return profiles, nil
}

func (s *Service) PreviewBotProfiles(ids []uint64) ([]BotProfileChange, error) {
	profiles, err := botProfiles(s.db, ids)
	if err != nil {
		return nil, err
	}
	used := botNamePool{}
	for _, p := range profiles {
		used[p.Manager], used[p.Club] = true, true
	}
	items := make([]BotProfileChange, 0, len(ids))
	for _, id := range ids {
		before := profiles[id]
		after := BotProfile{ID: id, Manager: used.next(botManager), Club: used.next(botClub), AvatarSeed: int64(botAvatarSeed())}
		for after.AvatarSeed == before.AvatarSeed {
			after.AvatarSeed = int64(botAvatarSeed())
		}
		items = append(items, BotProfileChange{Before: before, After: after})
	}
	return items, nil
}

func (p BotProfile) valid() bool {
	for _, v := range []string{p.Manager, p.Club} {
		if strings.TrimSpace(v) == "" || !utf8.ValidString(v) || utf8.RuneCountInString(v) > 64 || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return false
		}
	}
	return p.AvatarSeed >= 1 && p.AvatarSeed <= math.MaxInt32
}

func (s *Service) UpdateBotProfiles(items []BotProfileChange) error {
	if len(items) < 1 || len(items) > 100 {
		return ErrInvalid
	}
	ids := make([]uint64, len(items))
	for i, item := range items {
		if item.Before.ID != item.After.ID || !item.Before.valid() || !item.After.valid() || item.Before == item.After {
			return ErrInvalid
		}
		ids[i] = item.Before.ID
	}
	return publicError(s.db.Transaction(func(tx *gorm.DB) error {
		// Compare in Go so case-insensitive database collations cannot mask stale names.
		profiles, err := botProfiles(tx.Clauses(clause.Locking{Strength: "UPDATE"}), ids)
		if err != nil {
			return err
		}
		for _, item := range items {
			b, a := item.Before, item.After
			if profiles[b.ID] != b {
				return ErrConflict
			}
			write := tx.Model(&gameAccount{}).Where("id = ? AND is_bot = ? AND manager = ? AND club = ? AND avatar_seed = ?", b.ID, true, b.Manager, b.Club, b.AvatarSeed).
				UpdateColumns(map[string]any{"manager": a.Manager, "club": a.Club, "avatar_seed": a.AvatarSeed})
			if write.Error != nil {
				return write.Error
			}
			if write.RowsAffected != 1 {
				return ErrConflict
			}
		}
		return nil
	}))
}

func migrateBotProfiles(db *gorm.DB) error {
	// Zero marks legacy profiles. Guard writes too, so concurrent starts cannot reroll a team.
	var ids []uint64
	if err := db.Model(&gameAccount{}).Where("is_bot = ? AND avatar_seed = 0", true).Pluck("id", &ids).Error; err != nil || len(ids) == 0 {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		used := botNamePool{}
		for _, id := range ids {
			manager, club := used.next(botManager), used.next(botClub)
			if err := tx.Model(&gameAccount{}).Where("id = ? AND is_bot = ? AND avatar_seed = 0", id, true).
				Updates(gameAccount{Manager: manager, Club: club, AvatarSeed: botAvatarSeed()}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
