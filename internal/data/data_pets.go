package data

import ()

type nativePetExport struct {
	TotalPets       int                  `json:"total_pets"`
	UniqueSpecies   int                  `json:"unique_species"`
	BoxCount        int                  `json:"box_count"`
	BoxLimit        int                  `json:"box_limit"`
	Boxes           []nativePetBox       `json:"boxes"`
	PetCatalogCount int                  `json:"pet_catalog_count"`
	Pets            []nativePet          `json:"pets"`
	PetCatalog      []nativePetCatalog   `json:"pet_catalog"`
	SpeciesCounts   []nativeSpeciesCount `json:"species_counts"`

	PlayerLV           int                       `json:"player_lv"`
	HomeLV             int                       `json:"home_lv"`
	HomeStationedCount *int                      `json:"home_stationed_count"`
	HomeStationedLimit int                       `json:"home_stationed_limit"`
	HomeLaborLimit     int                       `json:"home_labor_limit"`
	PastureLimit       int                       `json:"pasture_limit"`
	LaborEfficiency    map[string]map[string]int `json:"labor_efficiency"`
	Ranches            []nativeRanchState        `json:"ranchs"`

	SixDimNames       map[string]string             `json:"six_dim_names"`
	LaborNames        map[string]string             `json:"labor_names"`
	HomeTalents       map[string]nativePetTalent    `json:"home_talents"`
	SkillInfo         map[string]nativePetSkillInfo `json:"skill_info"`
	GeneNames         map[string]string             `json:"gene_names"`
	GeneDesc          map[string]nativePetGeneInfo  `json:"gene_desc"`
	FeatureNames      map[string]nativePetName      `json:"feature_names"`
	BuildNames        map[string]string             `json:"build_names"`
	CatchItemNames    map[string]string             `json:"catch_item_names"`
	HeroNames         map[string]nativePetHero      `json:"hero_names"`
	ComprehensionRank map[string]string             `json:"comprehension_rank_names"`
	TalentGradeNames  map[string]nativePetGradeName `json:"talent_grade_names"`
}

type nativePetBox struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Limit int    `json:"limit"`
}

type nativePet struct {
	GUID       string  `json:"guid"`
	PetID      int     `json:"pet_id"`
	Name       string  `json:"name"`
	Lv         int     `json:"lv"`
	Rank       int     `json:"rank"`
	Grade      float64 `json:"grade"`
	GradeRank  int     `json:"grade_rank"`
	BoxIndex   int     `json:"box_index"`
	BoxName    string  `json:"box_name"`
	BoxSlot    int     `json:"box_slot"`
	FavorLV    int     `json:"favor_lv"`
	FavorVal   float64 `json:"favor_val"`
	Speed      float64 `json:"speed"`
	MountSpeed float64 `json:"mount_speed"`
	IsLock     bool    `json:"is_lock"`
	IsFlash    bool    `json:"is_flash"`
	IsColor    bool    `json:"is_color"`
	IsSpecial  bool    `json:"is_special"`
	Color      int     `json:"color"`
	Special    int     `json:"special"`

	MutationTimes int     `json:"mutation_times"`
	MutationInfo  any     `json:"mutation_info"`
	WorkBuildID   int64   `json:"work_build_id"`
	WorkBuildGUID int64   `json:"work_build_guid"`
	WorkBlockID   int64   `json:"work_block_id"`
	CapacityID    int     `json:"capacity_id"`
	ShowBuildGUID int64   `json:"show_build_guid"`
	MountRoulette int     `json:"mount_roulette_pos"`
	InHomeHub     bool    `json:"in_home_hub"`
	RanchRole     string  `json:"ranch_role"`
	RanchBlockID  int     `json:"ranch_block_id"`
	RanchSlot     int     `json:"ranch_slot"`
	FeatureID     int     `json:"feature_id"`
	PetTalentID   int     `json:"pet_talent_id"`
	HeroID        any     `json:"hero_id"`
	CatchItem     int64   `json:"catch_item"`
	CatchLV       int     `json:"catch_lv"`
	TalentIDs     []int64 `json:"talent_ids"`

	Labor         []nativePetLabor `json:"labor_info"`
	Comprehension []nativePetSix   `json:"comprehension"`
	Genes         []nativePetGene  `json:"genes"`
	Skill         []nativePetSkill `json:"skills"`

	Panel map[string]float64 `json:"panel_attrs"`
}

type nativePetLabor struct {
	LaborID      int     `json:"laborId"`
	LaborGrade   int     `json:"laborGrade"`
	SatietyVal   float64 `json:"satiety_val"`
	SatietyValue float64 `json:"satietyVal"`
}

type nativePetSix struct {
	AttrID    int     `json:"attr_id"`
	EnumID    int     `json:"enumId"`
	EnumTplID int     `json:"enumTplId"`
	Level     int     `json:"level"`
	InitLevel int     `json:"init_level"`
	Value     float64 `json:"value"`
	Panel     float64 `json:"comprehensionValue"`
	FeedFruit bool    `json:"feed_fruit"`
}

type nativePetGene struct {
	GeneID int `json:"gene_id"`
	GeneLV int `json:"gene_lv"`
	Pos    int `json:"pos"`
}

type nativePetSkill struct {
	SkillID int `json:"skill_id"`
	SkillLV int `json:"skill_lv"`
	Slot    int `json:"skill_slot"`
}

type nativePetTalent struct {
	Name  string `json:"name"`
	Level int    `json:"level"`
	Desc  string `json:"desc"`
}

type nativePetSkillInfo struct {
	Name    string `json:"name"`
	Element []int  `json:"element"`
}

type nativePetGeneInfo struct {
	Rarity int    `json:"rarity"`
	Score  int    `json:"score"`
	Desc   string `json:"desc"`
}

type nativePetName struct {
	Name string `json:"name"`
}

type nativePetHero struct {
	ConfigID int    `json:"config_id"`
	Name     string `json:"name"`
}

type nativePetGradeName struct {
	Name  string `json:"name"`
	Range []int  `json:"range"`
}

type nativePetCatalog struct {
	PetID             int  `json:"pet_id"`
	ObtainCount       int  `json:"obtain_count"`
	StarSoulDone      bool `json:"star_soul_done"`
	StarSoulRemaining int  `json:"star_soul_remaining"`
	Status            int  `json:"status"`
}

type nativeSpeciesCount struct {
	PetID int    `json:"pet_id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}
