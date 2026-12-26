package game

import "gorm.io/gorm"

func loadCatalogProfiles(tx *gorm.DB, ids ...uint64) (map[uint64]playerProfile, error) {
	var rows []gameVersionProfile
	q := tx.Table("game_version_profiles p").Select("p.*").Joins("JOIN game_versions v ON v.id=p.version_id AND v.tombstoned = ?", false)
	if len(ids) > 0 {
		q = q.Where("p.version_id IN ?", ids)
		tx = tx.Where("version_id IN ?", ids)
	}
	if err := q.Scan(&rows).Error; err != nil {
		return nil, err
	}
	profiles := make(map[uint64]playerProfile, len(rows))
	var values []gameVersionAttributes
	if err := tx.Find(&values).Error; err != nil {
		return nil, err
	}
	byID := make(map[uint64]gameVersionAttributes, len(values))
	for _, a := range values {
		byID[a.VersionID] = a
	}
	for _, row := range rows {
		a, ok := byID[row.VersionID]
		if !ok {
			return nil, errInternal
		}
		p := row.profile()
		p.BaseAttributes, p.AttributeSource = a.Attributes, a.Source
		p.BaseStats = a.Attributes.Summary()
		profiles[row.VersionID] = p
	}
	return profiles, nil
}
